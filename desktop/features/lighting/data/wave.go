package data

func (s Store) WavePeriods(profile int) (map[int]int, error) {
	rows, err := s.DB.Query("SELECT step, period_ms FROM wave_timing WHERE profile=?", profile)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]int{}
	for rows.Next() {
		var step, ms int
		if err := rows.Scan(&step, &ms); err != nil {
			return nil, err
		}
		out[step] = ms
	}
	return out, rows.Err()
}
func (s Store) SetWavePeriod(profile, step, ms int) error {
	if ms == 0 {
		_, err := s.DB.Exec("DELETE FROM wave_timing WHERE profile=? AND step=?", profile, step)
		return err
	}
	_, err := s.DB.Exec(`INSERT INTO wave_timing(profile,step,period_ms) VALUES(?,?,?)
 ON CONFLICT(profile,step) DO UPDATE SET period_ms=excluded.period_ms`, profile, step, ms)
	return err
}
