package tavily

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/aky/aky_agent/pkg/httpclient"
)

func DoTavilySearch(ctx context.Context, req *SearchRequest) (*SearchResponse, error) {

	if req == nil {
		return nil, fmt.Errorf("nil request")
	}

	// apply defaults
	req.Normalize()

	var res SearchResponse
	_, err := httpclient.GetClient().Do(ctx, &httpclient.RequestOptions{
		Method:        "POST",
		URL:           "https://api.tavily.com/search",
		Headers:       map[string]string{"Authorization": "Bearer " + os.Getenv("TAVILY_API_KEY")},
		Body:          req,
		ReadTimeout:   30 * time.Second,
		LogReqRes:     false,
		ResponseModel: &res,
	})
	if err != nil {
		return nil, err
	}
	return &res, nil
}
