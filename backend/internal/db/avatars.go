package db

import "context"

// 0 means initials, 1..10 are built-in portraits, -1 is a processed upload.
func (db *DB) SetAvatar(ctx context.Context, id int64, avatar int, photo []byte) error {
	tag, err := db.Pool.Exec(ctx, `UPDATE users SET avatar=$2, avatar_image=$3, updated_at=now()
 WHERE id=$1 AND role IN ('student','teacher') AND status='active'`, id, avatar, photo)
	if err != nil {
		return userDBError("save avatar", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}

func (db *DB) AvatarPhoto(ctx context.Context, viewer, owner int64) ([]byte, error) {
	var photo []byte
	err := db.Pool.QueryRow(ctx, `SELECT avatar_image FROM users WHERE id=$2 AND status='active' AND avatar=-1
 AND ($1=$2 OR EXISTS (SELECT 1 FROM teacher_students ts WHERE `+activeStudentCard+`))`, viewer, owner).Scan(&photo)
	if err != nil {
		return nil, userDBError("read avatar", err)
	}
	return photo, nil
}
