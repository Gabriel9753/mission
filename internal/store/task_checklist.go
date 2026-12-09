package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const TaskChecklistLimit = 40

var ErrChecklistLimit = errors.New("task checklist is full")

type ChecklistStep struct {
	ID    int64  `json:"id,omitempty"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

type ChecklistChange struct {
	StepID int64
	Action string
	Title  string
	Done   bool
	Key    pgtype.UUID
}

const editableChecklistTask = `t.id=$2 AND t.assignee_id=$1 AND t.deleted_at IS NULL
	AND t.archived_at IS NULL AND t.completed_at IS NULL`

const taskChecklistQuery = `SELECT COALESCE((SELECT jsonb_agg(
	jsonb_build_object('id',s.id,'title',s.title,'done',s.done) ORDER BY s.id)
	FROM task_checklist_steps s WHERE s.task_id=t.id), '[]'::jsonb) FROM tasks t WHERE ` + editableChecklistTask

func (s Planner) TaskChecklist(ctx context.Context, account, task int64) ([]ChecklistStep, error) {
	var steps []ChecklistStep
	err := s.DB.QueryRow(ctx, taskChecklistQuery, account, task).Scan(&steps)
	return steps, err
}

func (s Planner) ChangeTaskChecklist(ctx context.Context, account, task int64, change ChecklistChange) ([]ChecklistStep, error) {
	var steps []ChecklistStep
	err := s.write(ctx, func(tx pgx.Tx) error {
		var id int64
		if err := tx.QueryRow(ctx, `SELECT t.id FROM tasks t WHERE `+editableChecklistTask+
			` AND EXISTS (SELECT 1 FROM accounts WHERE id=$1 AND disabled_at IS NULL) FOR UPDATE`, account, task).Scan(&id); err != nil {
			return err
		}
		switch change.Action {
		case "add":
			var room bool
			if err := tx.QueryRow(ctx, `SELECT count(*) < $2 FROM task_checklist_steps
				WHERE task_id=$1 AND request_key IS DISTINCT FROM $3`, id, TaskChecklistLimit, change.Key).Scan(&room); err != nil {
				return err
			}
			if !room {
				return ErrChecklistLimit
			}
			if _, err := tx.Exec(ctx, `INSERT INTO task_checklist_steps (task_id,title,request_key)
				VALUES ($1,$2,$3) ON CONFLICT (task_id,request_key) DO NOTHING`, id, change.Title, change.Key); err != nil {
				return err
			}
		case "done":
			result, err := tx.Exec(ctx, `UPDATE task_checklist_steps SET done=$3 WHERE task_id=$1 AND id=$2`, id, change.StepID, change.Done)
			if err != nil {
				return err
			}
			if result.RowsAffected() == 0 {
				return pgx.ErrNoRows
			}
		case "remove":
			if _, err := tx.Exec(ctx, `DELETE FROM task_checklist_steps WHERE task_id=$1 AND id=$2`, id, change.StepID); err != nil {
				return err
			}
		default:
			return ErrConflict
		}
		return tx.QueryRow(ctx, taskChecklistQuery, account, id).Scan(&steps)
	})
	return steps, err
}
