package response

import "context"

// Personal preference fields are deliberately absent from the public TripResponse.
type MyTripResponse struct {
	TripResponse
	Hidden bool `json:"hidden"`
}

type MyTripListResponse struct {
	Trips      []MyTripResponse `json:"trips"`
	HasMore    *bool            `json:"hasMore,omitempty"`
	NextCursor string           `json:"nextCursor,omitempty"`
}

func (r *MyTripListResponse) ResolveImageURLs(ctx context.Context, signer ImageURLSigner) error {
	for i := range r.Trips {
		if err := r.Trips[i].ResolveImageURLs(ctx, signer); err != nil {
			return err
		}
	}
	return nil
}
