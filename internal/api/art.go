package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/tilnp/cassetta/internal/api/gen"
	"github.com/tilnp/cassetta/internal/domain/errs"
	"github.com/tilnp/cassetta/internal/services/art"
)

// Art answers covers; services/art implements it, deciding what the caller may see.
type Art interface {
	Cover(ctx context.Context, kind art.Kind, id int64, size art.Size, a art.Signed) ([]byte, error)
	Addresses(ctx context.Context) (art.Addresses, error)
}

// coverCacheControl lets a browser, and no proxy, keep a cover for a day (ADR-0022): one hidden since can show for as long.
const coverCacheControl = "private, max-age=86400"

func (s strictServer) GetCover(ctx context.Context, req gen.GetCoverRequestObject) (gen.GetCoverResponseObject, error) {
	if s.art == nil {
		return nil, errs.ErrUnavailable
	}
	size := art.Small
	if req.Params.Size == gen.Large {
		size = art.Large
	}
	cover, err := s.art.Cover(ctx, art.Kind(req.Kind), req.Id, size, art.Signed{Cover: req.Params.Cover, Sig: req.Params.Sig})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(cover)
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`
	if matches(deref(req.Params.IfNoneMatch), etag) {
		return gen.GetCover304Response{Headers: gen.GetCover304ResponseHeaders{CacheControl: coverCacheControl, ETag: etag}}, nil
	}
	return gen.GetCover200ImagejpegResponse{
		Body: bytes.NewReader(cover), ContentLength: int64(len(cover)),
		Headers: gen.GetCover200ResponseHeaders{CacheControl: coverCacheControl, ETag: etag},
	}, nil
}

// matches says whether an If-None-Match header names etag (RFC 9110 section 13.1.2: compared weakly, "*" is any). Cassetta's
// own tags have no comma.
func matches(ifNoneMatch, etag string) bool {
	for tag := range strings.SplitSeq(ifNoneMatch, ",") {
		if tag = strings.TrimSpace(tag); tag == "*" || strings.TrimPrefix(tag, "W/") == etag {
			return true
		}
	}
	return false
}
