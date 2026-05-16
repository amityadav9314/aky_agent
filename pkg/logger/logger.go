package logger

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
)

const requestIDKey = "crId"

type JsonLog struct {
	Msg        string `json:"msg"`
	CrId       string `json:"crId"`
	Req        string `json:"req"`
	Res        string `json:"res"`
	MetricName string `json:"metricName,omitempty"`
}

func Info(ctx context.Context, msg string, request any, response any) {
	logMessage(ctx, msg, "", request, response)
}

func Error(ctx context.Context, msg string, metricName string, request any, response any) {
	logMessage(ctx, msg, metricName, request, response)
}

func logMessage(ctx context.Context, msg string, metricName string, request any, response any) {
	crId, _ := ctx.Value(requestIDKey).(string)
	reqStr := toString(request)
	resStr := toString(response)
	jsonLog := JsonLog{
		CrId:       crId,
		Req:        reqStr,
		Res:        resStr,
		Msg:        msg,
		MetricName: metricName,
	}
	jsonByte, err := json.Marshal(jsonLog)
	if err != nil {
		panic("Can not convert to json for logging. Error: " + string(err.Error()))
	}

	log.Println(string(jsonByte))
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
