package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

func (s SettingsStore) SaveThemeAsset(ctx context.Context, a settings.ThemeAsset) error {
	t, err := s.m.Begin(ctx, pipeline.InstanceFile())
	if err != nil {
		return err
	}
	defer t.Rollback()
	_, err = t.(*tx).sql.ExecContext(ctx, `INSERT INTO theme_asset
		(id, org_id, workspace_id, project_id, content_type, content)
		VALUES (?, ?, ?, ?, ?, ?)`, a.ID, a.Scope.OrgID, a.Scope.WorkspaceID, a.Scope.ProjectID, a.ContentType, a.Bytes)
	if err != nil {
		return err
	}
	return t.Commit()
}

func (s SettingsStore) ThemeAsset(ctx context.Context, id string) (settings.ThemeAsset, bool, error) {
	a := settings.ThemeAsset{ID: id}
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		return q.QueryRowContext(ctx, `SELECT org_id, workspace_id, project_id, content_type, content
			FROM theme_asset WHERE id = ?`, id).Scan(&a.Scope.OrgID, &a.Scope.WorkspaceID, &a.Scope.ProjectID, &a.ContentType, &a.Bytes)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return settings.ThemeAsset{}, false, nil
	}
	return a, err == nil, err
}

func (p cascadeSQL) validateThemeImages(ctx context.Context, r settings.Row, ids []string) error {
	check := func(q Querier) error {
		for _, id := range ids {
			var scope settings.Scope
			err := q.QueryRowContext(ctx, `SELECT org_id, workspace_id, project_id FROM theme_asset WHERE id = ?`, id).
				Scan(&scope.OrgID, &scope.WorkspaceID, &scope.ProjectID)
			if errors.Is(err, sql.ErrNoRows) {
				return pipeline.Errorf(pipeline.CodeValidation, "theme image is not available at this level")
			}
			if err != nil {
				return err
			}
			if r.Key == settings.KeyLogo && scope.Level() != r.Level {
				return pipeline.Errorf(pipeline.CodeValidation, "upload a logo at this level")
			}
			if scope.Level() == settings.LevelInstance {
				continue
			}
			if scope.OrgID != p.file.OrgID ||
				(scope.Level() == r.Level && scope.ID(r.Level) != r.ScopeID) ||
				(scope.Level() == settings.LevelProject && r.Level != settings.LevelProject) ||
				(scope.Level() == settings.LevelWorkspace && r.Level == settings.LevelOrg) {
				return pipeline.Errorf(pipeline.CodeValidation, "theme image is not available at this level")
			}
			if scope.Level() == settings.LevelWorkspace && r.Level == settings.LevelProject {
				var workspace string
				if err := p.q.QueryRowContext(ctx, `SELECT workspace_id FROM project WHERE project_id = ?`, r.ScopeID).Scan(&workspace); err != nil {
					return err
				}
				if workspace != scope.WorkspaceID {
					return pipeline.Errorf(pipeline.CodeValidation, "theme image is not available at this level")
				}
			}
		}
		return nil
	}
	if p.file.Kind == pipeline.FileInstance {
		return check(p.q)
	}
	return p.m.Read(ctx, pipeline.InstanceFile(), check)
}
