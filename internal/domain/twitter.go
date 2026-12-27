package domain

import "time"

type Entities struct {
	Hashtags []struct {
		Tag string `json:"tag"`
	} `json:"hashtags"`
	Urls []struct {
		ExpUrl string `json:"expanded_url"`
	} `json:"urls"`
}

type Data struct {
	CreatedAt time.Time `json:"created_at"`
	Entities  Entities  `json:"entities"`
	Id        string    `json:"id"`
	Text      string    `json:"text"`
}

type TwtResponse struct {
	Username string `json:"username"`
	Data     []Data `json:"data"`
	Meta     struct {
		NewestId string `json:"newest_id"`
	} `json:"meta"`
}
