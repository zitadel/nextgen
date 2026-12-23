package project

import "github.com/zitadel/nextgen/internal/domain"

// LinkTargetColumns returns the values of the link_target_origin and
// link_target_path columns. A nil target writes NULL to both.
func LinkTargetColumns(target *domain.LinkTarget) (origin, path *string) {
	if target == nil {
		return nil, nil
	}
	return &target.Origin, &target.Path
}

// LinkTargetFromColumns reads the two columns back. They are written
// together, so NULL in one means no link target was set.
func LinkTargetFromColumns(origin, path *string) *domain.LinkTarget {
	if origin == nil || path == nil {
		return nil
	}
	return &domain.LinkTarget{Origin: *origin, Path: *path}
}
