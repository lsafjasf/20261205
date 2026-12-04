package api

import (
	"net/http"
	"strconv"
)

func parseIndex(writer http.ResponseWriter, raw string) (int, bool) {
	index, err := strconv.Atoi(raw)
	if err != nil || index < 0 {
		writeError(writer, http.StatusBadRequest, "invalid_index", "word index must be a non-negative integer")
		return 0, false
	}
	return index, true
}
