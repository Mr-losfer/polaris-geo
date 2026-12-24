package store

// InsertVisit 写入一条访问记录并回填 ID。
func (s *Store) InsertVisit(v *Visit) error {
	res, err := s.db.Exec(
		`INSERT INTO visits(ts, event, path, title, referer, source, engine, device, visitor_id, session_id, ip_hash, ua, country, article_id, link_id, meta_json)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		v.Ts, v.Event, v.Path, v.Title, v.Referer, v.Source, v.Engine, v.Device, v.VisitorID,
		v.SessionID, v.IPHash, v.UA, v.Country, v.ArticleID, v.LinkID, v.MetaJSON,
	)
	if err != nil {
		return err
	}
	id, _ := res.LastInsertId()
	v.ID = id
	return nil
}

// CountVisits 返回访问总数。
func (s *Store) CountVisits() (int64, error) {
	var n int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM visits`).Scan(&n)
	return n, err
}

// DeleteVisitsBefore 删除指定时间之前的访问记录，返回删除行数。
func (s *Store) DeleteVisitsBefore(cutoff int64) (int64, error) {
	res, err := s.db.Exec(`DELETE FROM visits WHERE ts < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
