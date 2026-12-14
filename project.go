package main

import (
	"encoding/json"
	"io"
)

func project(in io.Reader, out io.Writer, fields []string, single bool) error {
	type record map[string]json.RawMessage
	pick := func(r record) record {
		result := record{}
		for _, field := range fields {
			if v, ok := r[field]; ok {
				result[field] = v
			}
		}
		return result
	}
	d := json.NewDecoder(in)
	e := json.NewEncoder(out)
	e.SetEscapeHTML(false)
	if single {
		var row record
		if err := d.Decode(&row); err != nil {
			return err
		}
		return e.Encode(pick(row))
	}
	var rows []record
	if err := d.Decode(&rows); err != nil {
		return err
	}
	for i, row := range rows {
		rows[i] = pick(row)
	}
	return e.Encode(rows)
}
