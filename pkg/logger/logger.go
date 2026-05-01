package logger

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

func Info(c *gin.Context, msg string, request any, response any) {
	crId, _ := c.Get("crId")
	reqStr := toString(request)
	resStr := toString(response)
	log.Println(crId, msg, reqStr, resStr)
}
func toString(v any) string {
	if v == nil {
		return ""
	}

	switch val := v.(type) {

	case string:
		return val

	case []byte:
		return string(val)

	case *http.Response:
		// don’t try to marshal whole response
		return fmt.Sprintf("status=%s", val.Status)

	default:
		b, err := json.Marshal(val)
		if err != nil {
			return fmt.Sprintf("%v", val)
		}
		return string(b)
	}
}
