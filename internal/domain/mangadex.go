package domain

type MDData struct {
	ID string `json:"id"`
}

type MangaDexResp struct {
	Result string   `json:"result"`
	Data   []MDData `json:"data"`
}
