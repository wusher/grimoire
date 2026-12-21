package grimoire

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type Change struct {
	Action  string
	Name    string
	Message string
	Home    string
}

func Hone(paths Paths, dryRun bool) ([]Change, error) {
	unlock, err := lockBindings(paths)
	if err != nil {
		return nil, err
	}
	defer unlock()
	if err := recoverBindingMutation(paths); err != nil {
		return nil, err
	}
	// Namespace renames run before the owned-link loop below. That loop leaves
	// a link whose target exists and has no catalog match alone, so an old link
	// is never released or removed before it is renamed.
	namespaceChanges, err := honeNamespaceRenames(paths, dryRun)
	if err != nil {
		return nil, err
	}
	catalog, err := LoadCatalog(paths)
	if err != nil {
		return nil, err
	}
	ownership, err := configuredOwnership(paths)
	if err != nil {
		return nil, err
	}
	before := ownership.clone()
	plan := &symlinkPlan{}
	var adopted []ownedLink
	changes := namespaceChanges

	for _, skill := range catalog.Skills {
		for _, home := range paths.KnownResourceHomes(skill.Kind) {
			link := filepath.Join(home, skill.LinkName())
			actual, linkErr := linkTarget(link)
			if os.IsNotExist(linkErr) {
				continue
			}
			if linkErr != nil {
				return changes, fmt.Errorf("inspect installed link %s: %w", link, linkErr)
			}
			recorded, tracked := ownership.target(link)
			if !samePath(actual, skill.Dir) || tracked && samePath(actual, recorded) {
				continue
			}
			ownership.set(link, actual)
			adopted = append(adopted, ownedLink{Path: link, Target: actual})
			changes = append(changes, Change{Action: "adopted", Name: skill.Name, Message: "recorded existing valid link", Home: home})
		}
	}

	for _, record := range append([]ownedLink(nil), ownership.Links...) {
		kind, known := knownResourceKind(paths, record.Path)
		if !known {
			continue
		}
		actual, linkErr := linkTarget(record.Path)
		if linkErr != nil && !os.IsNotExist(linkErr) {
			return changes, fmt.Errorf("inspect owned link %s: %w", record.Path, linkErr)
		}
		if os.IsNotExist(linkErr) || !samePath(actual, record.Target) {
			ownership.remove(record.Path)
			changes = append(changes, Change{Action: "released", Name: filepath.Base(record.Path), Message: "link is missing or was replaced", Home: filepath.Dir(record.Path)})
			continue
		}
		wanted, findErr := catalog.findByLinkName(kind, filepath.Base(record.Path))
		if findErr != nil {
			changes = append(changes, Change{Action: "clash", Name: filepath.Base(record.Path), Message: "two " + kind.Plural() + " use this name. Rename one", Home: filepath.Dir(record.Path)})
			continue
		}
		if wanted != nil {
			if samePath(actual, wanted.Dir) {
				continue
			}
			snapshot, err := snapshotSymlink(record.Path)
			if err != nil {
				return changes, fmt.Errorf("inspect owned link %s: %w", record.Path, err)
			}
			if err := plan.Replace(record.Path, snapshot, wanted.Dir, true); err != nil {
				return changes, fmt.Errorf("plan owned link repair: %w", err)
			}
			ownership.set(record.Path, wanted.Dir)
			changes = append(changes, Change{Action: "fixed", Name: wanted.Name, Message: "pointed at the bound skill", Home: filepath.Dir(record.Path)})
			continue
		}
		if _, targetErr := os.Stat(actual); targetErr == nil {
			continue
		} else if !os.IsNotExist(targetErr) {
			return changes, fmt.Errorf("inspect owned target %s: %w", actual, targetErr)
		}
		snapshot, err := snapshotSymlink(record.Path)
		if err != nil {
			return changes, fmt.Errorf("inspect owned link %s: %w", record.Path, err)
		}
		if err := plan.Remove(record.Path, snapshot); err != nil {
			return changes, fmt.Errorf("plan stale owned link removal: %w", err)
		}
		ownership.remove(record.Path)
		changes = append(changes, Change{Action: "removed", Name: filepath.Base(record.Path), Message: "owned target is gone", Home: filepath.Dir(record.Path)})
	}
	hookChanges, restoreSettings, err := repairHooks(catalog, &ownership, dryRun)
	changes = append(changes, hookChanges...)
	if err != nil {
		return nil, errors.Join(err, restoreSettings())
	}
	if dryRun {
		return changes, nil
	}
	if err := plan.Apply(); err != nil {
		return nil, errors.Join(err, restoreSettings())
	}
	for _, record := range adopted {
		actual, err := linkTarget(record.Path)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("verify adopted link %s: %w", record.Path, err), plan.Rollback(), restoreSettings())
		}
		if !samePath(actual, record.Target) {
			return nil, errors.Join(fmt.Errorf("adopted link %s changed before ownership could be saved", record.Path), plan.Rollback(), restoreSettings())
		}
	}
	if err := plan.Verify(); err != nil {
		return nil, errors.Join(fmt.Errorf("verify honed links before saving ownership: %w", err), plan.Rollback(), restoreSettings())
	}
	rollback := func() error { return errors.Join(plan.Rollback(), restoreSettings()) }
	if _, err := commitOwnershipUpdate(paths, before, ownership, rollback); err != nil {
		return nil, err
	}
	return changes, nil
}

// honeNamespaceRenames moves owned skill links, and their catalog links, from
// an older name to the current namespaced link name. With dryRun it only
// reports.
func honeNamespaceRenames(paths Paths, dryRun bool) ([]Change, error) {
	if paths.Repo != "" || legacyBindingRoot(paths) {
		return nil, nil
	}
	bindings, err := configuredBindings(paths)
	if err != nil {
		return nil, err
	}
	ownership, err := configuredOwnership(paths)
	if err != nil {
		return nil, err
	}
	var result namespaceResult
	for _, binding := range bindings {
		var sources []string
		for _, rel := range binding.Skills {
			sources = append(sources, filepath.Join(binding.Path, filepath.FromSlash(rel)))
		}
		found := namespaceRenames(paths, ownership, sources, func(source string) (string, string) {
			rel, _ := filepath.Rel(binding.Path, source)
			return repoLinkAndSelector(binding.Path, rel)
		})
		result.renames = append(result.renames, found.renames...)
		result.changes = append(result.changes, found.changes...)
		result.mergeStale(found)
	}
	var changes []Change
	for _, change := range result.changes {
		changes = append(changes, Change(change))
	}
	if len(result.renames) == 0 && len(result.staleCatalog) == 0 {
		return changes, nil
	}
	updatedOwnership := ownership.clone()
	applyOwnershipRenames(&updatedOwnership, result.renames)
	plan, err := planInstalledRenames(result.renames)
	if err != nil {
		return nil, err
	}
	mutation, err := prepareBindingMutationStale(paths, bindings, cloneBindings(bindings), false, false, result.staleCatalog)
	if err != nil {
		return nil, err
	}
	mutation.SetLinkAndOwnershipUpdate(plan, ownership, updatedOwnership)
	if count := mutation.CatalogChangeCount(); count > 0 {
		changes = append(changes, Change{Action: "catalog", Name: "catalog", Message: fmt.Sprintf("%d catalog link%s moved", count, plural(count)), Home: paths.CatalogRoot(SkillKind)})
	}
	if dryRun {
		return changes, nil
	}
	if err := mutation.Commit(); err != nil {
		return nil, err
	}
	return changes, nil
}
