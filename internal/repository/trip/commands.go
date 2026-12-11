package trip

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const tableProcessedCommands = "processed_commands"

func (r *Repository) CommandExists(ctx context.Context, commandID uuid.UUID) (bool, error) {
	ctx, cancel := r.withTimeout(ctx)
	defer cancel()

	query, args, err := r.psql.Select("command_id").
		From(tableProcessedCommands).
		Where("command_id = ?", commandID).
		ToSql()
	if err != nil {
		return false, fmt.Errorf("build select processed command: %w", err)
	}

	var found uuid.UUID
	if err := r.db.Executor(ctx).QueryRow(ctx, query, args...).Scan(&found); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("select processed command: %w", err)
	}
	return true, nil
}

func (r *Repository) InsertProcessedCommand(ctx context.Context, commandID, tripID uuid.UUID) (bool, error) {
	ctx, cancel := r.withTimeout(ctx)
	defer cancel()

	query, args, err := r.psql.Insert(tableProcessedCommands).
		Columns("command_id", "trip_id").
		Values(commandID, tripID).
		Suffix("ON CONFLICT (command_id) DO NOTHING").
		ToSql()
	if err != nil {
		return false, fmt.Errorf("build insert processed command: %w", err)
	}

	tag, err := r.db.Executor(ctx).Exec(ctx, query, args...)
	if err != nil {
		return false, fmt.Errorf("insert processed command: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}
