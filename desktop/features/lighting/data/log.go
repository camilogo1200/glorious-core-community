package data

import (
	"gmmkctl/desktop/features/lighting/domain"
	"time"
)

func (s Store) Observe(p int, o domain.Observation) error {
	_, err := s.DB.Exec("INSERT INTO observations(at,profile,code,colour,level,result,observed) VALUES(?,?,?,?,?,?,?)", time.Now().UnixMilli(), p, o.Code, o.Colour, o.Level, o.Result, o.Observed)
	return err
}
