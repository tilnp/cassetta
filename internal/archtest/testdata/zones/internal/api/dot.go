package api

import . "time"

func zone() (*Location, error) {
	return LoadLocation("Europe/Ljubljana")
}
