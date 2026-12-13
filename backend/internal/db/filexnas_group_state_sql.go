package db

import (
	"context"
	"database/sql"
	"errors"
)

// Filexnas group suspension is a small extension of upstream groups. No
// membership or grant is deleted when the group is switched off.
func (g *GroupSQL) SetFilexnasGroupEnabled(ctx context.Context, id int64, enabled bool) error {
	return RunInTx(ctx, g.conn, func(ctx context.Context) error {
		row, err := g.GetGroup(ctx, id)
		if err != nil {
			return err
		}
		if row.DirectoryID != "" {
			return errors.New("group state is managed by its directory")
		}
		var source string
		err = g.db(ctx).QueryRowContext(ctx, g.q(`SELECT source FROM filexnas_group_metadata WHERE group_id=?`), id).Scan(&source)
		if errors.Is(err, sql.ErrNoRows) {
			_, err = g.db(ctx).ExecContext(ctx, g.q(`INSERT INTO filexnas_group_metadata(group_id,source,enabled) VALUES(?,'manual',?)`), id, g.b(enabled))
			return err
		}
		if err != nil {
			return err
		}
		if source != "manual" {
			return errors.New("group state is managed by its directory")
		}
		_, err = g.db(ctx).ExecContext(ctx, g.q(`UPDATE filexnas_group_metadata SET enabled=? WHERE group_id=?`), g.b(enabled), id)
		return err
	})
}
