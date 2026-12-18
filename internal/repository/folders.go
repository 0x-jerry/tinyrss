package repository

import "database/sql"

func (r *Repo) CreateFolder(name string) (Folder, error) {
	var f Folder
	err := r.DB.QueryRow(`INSERT INTO folders(name, sort_order) VALUES (?, COALESCE((SELECT MAX(sort_order)+1 FROM folders), 0)) RETURNING id, name, sort_order`, name).
		Scan(&f.ID, &f.Name, &f.SortOrder)
	if isUnique(err) {
		return f, ErrConflict{what: "folder name already exists", code: "folder_name_conflict"}
	}
	return f, err
}

func (r *Repo) ListFolders() ([]Folder, error) {
	rows, err := r.DB.Query(`SELECT f.id, f.name, f.sort_order,
		COALESCE((SELECT COUNT(*) FROM feeds fd JOIN items i ON i.feed_id = fd.id
			WHERE fd.folder_id = f.id AND i.is_read = 0), 0)
		FROM folders f ORDER BY f.sort_order, f.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Folder{}
	for rows.Next() {
		var f Folder
		if err := rows.Scan(&f.ID, &f.Name, &f.SortOrder, &f.Unread); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *Repo) GetFolder(id int) (Folder, error) {
	var f Folder
	err := r.DB.QueryRow(`SELECT id, name, sort_order FROM folders WHERE id = ?`, id).
		Scan(&f.ID, &f.Name, &f.SortOrder)
	if err == sql.ErrNoRows {
		return f, ErrNotFound{what: "folder", code: "folder_not_found"}
	}
	return f, err
}

func (r *Repo) UpdateFolder(id int, name string) error {
	res, err := r.DB.Exec(`UPDATE folders SET name = ? WHERE id = ?`, name, id)
	if isUnique(err) {
		return ErrConflict{what: "folder name already exists", code: "folder_name_conflict"}
	}
	if err != nil {
		return err
	}
	return requireAffected(res, "folder")
}

func (r *Repo) ReorderFolders(ids []int) ([]Folder, error) {
	tx, err := r.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	rows, err := tx.Query(`SELECT id FROM folders`)
	if err != nil {
		return nil, err
	}
	existing := map[int]bool{}
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		existing[id] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(ids) != len(existing) {
		return nil, ErrConflict{what: "folder order must include every folder", code: "folder_order_invalid"}
	}
	seen := map[int]bool{}
	for i, id := range ids {
		if !existing[id] || seen[id] {
			return nil, ErrConflict{what: "folder order must include every folder once", code: "folder_order_invalid"}
		}
		seen[id] = true
		if _, err := tx.Exec(`UPDATE folders SET sort_order = ? WHERE id = ?`, i, id); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return r.ListFolders()
}

func (r *Repo) DeleteFolder(id int) error {
	// ON DELETE SET NULL folds its feeds into uncategorized automatically.
	res, err := r.DB.Exec(`DELETE FROM folders WHERE id = ?`, id)
	if err != nil {
		return err
	}
	return requireAffected(res, "folder")
}
