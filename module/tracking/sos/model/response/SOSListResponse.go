package response

type SOSListResponse struct {
	Items  []SOSResponse `json:"items"`
	Limit  int           `json:"limit"`
	Offset int           `json:"offset"`
}
