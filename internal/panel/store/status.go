package store

import "context"

// ServerByStatusSlug returns the server whose public page has this address.
func (s *Store) ServerByStatusSlug(ctx context.Context, slug string) (Server, error) {
	return one(ctx, s.R, scanServer, selectServer+"WHERE s.status_slug = ?", "", slug)
}
