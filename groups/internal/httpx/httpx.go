package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
)

type APIResponse struct {
	StatusCode int `json:"statusCode"`
	IntOpCode  int `json:"intOpCode"`
	Data       any `json:"data"`
}

func MethodGuard(expectedMethod string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != expectedMethod {
			WriteJSON(w, http.StatusMethodNotAllowed, 1001, []map[string]string{{"message": "Metodo no permitido"}})
			return
		}
		next(w, r)
	}
}

func DecodeBody(r *http.Request, target any) error {
	defer r.Body.Close()

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(target); err != nil {
		return err
	}

	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("el body contiene datos extra")
	}

	return nil
}

func WriteJSON(w http.ResponseWriter, statusCode int, opCode int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	response := APIResponse{
		StatusCode: statusCode,
		IntOpCode:  opCode,
		Data:       data,
	}

	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Printf("error al serializar respuesta: %v", err)
	}
}
