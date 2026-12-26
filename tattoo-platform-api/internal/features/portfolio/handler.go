package portfolio

import (
	"context"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"tt-platform-api/internal/api"
	"tt-platform-api/internal/features/tenancy"
	"tt-platform-api/internal/platform/media"
	"tt-platform-api/internal/platform/rls"
	"tt-platform-api/internal/platform/storage"
)

// Handler serves the media operations; httpx delegates to it. The access guard has
// already applied each operation's role rule and the stale-tab rule. The tenant always
// comes from the principal.
type Handler struct {
	svc *Service
}

// NewHandler returns a Handler on svc.
func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// fileCacheControl lets the browser keep a variant for an hour. A variant never changes
// under its URL, but it is private: it was read through the caller's scope.
const fileCacheControl = "private, max-age=3600"

var (
	errUnauthenticated = api.Error{Code: "unauthenticated", Message: "sign in required"}
	errNoActiveStudio  = api.Error{Code: "no_active_studio", Message: "choose a studio first"}
	errOwnerOnly       = api.Error{Code: "owner_only", Message: "only the studio owner can do this"}
	errNotFound        = api.Error{Code: "media_not_found", Message: "no such media"}
	errBadType         = api.Error{Code: "invalid_media_type", Message: "send a JPEG, PNG or WebP image"}
	errBadSize         = api.Error{Code: "invalid_media_size", Message: "the image must be at most 20 MiB"}
	errIncomplete      = api.Error{Code: "upload_incomplete", Message: "the file has not been fully uploaded"}
	errUnavailable     = api.Error{Code: "uploads_unavailable", Message: "uploads are not available right now"}
)

// fileName is a variant's file name in the URL: its box label and format.
var fileName = regexp.MustCompile(`^([0-9]{1,5})\.(jpg|png)$`)

// principal returns the caller and whether they are signed in, and whether they have an
// active studio.
func principal(ctx context.Context) (p tenancy.Principal, signedIn, hasStudio bool) {
	p, ok := tenancy.PrincipalFrom(ctx)
	return p, ok, ok && p.TenantID != uuid.Nil
}

// inactiveGuest reports whether p is a guest outside every access window. The operations
// on one post or media answer such a guest that item's 404 (ruling T3): the access guard
// lets them through (accessMemberItem), and they would read nothing as guest_inactive
// anyway, but the answer does not hang on that.
func inactiveGuest(p tenancy.Principal) bool {
	return p.Role == string(rls.RoleGuest) && !p.GuestActive
}

// CreateMediaUpload starts an upload.
func (h *Handler) CreateMediaUpload(ctx context.Context, req api.CreateMediaUploadRequestObject) (api.CreateMediaUploadResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.CreateMediaUpload401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.CreateMediaUpload403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.CreateMediaUpload400JSONResponse{Code: "invalid_request", Message: "a body is required"}, nil
	}
	up, err := h.svc.CreateUpload(ctx, p, string(req.Body.Kind), req.Body.ContentType, req.Body.Bytes)
	switch {
	case err == nil:
		return api.CreateMediaUpload201JSONResponse{
			MediaId: up.MediaID, UploadUrl: up.URL, UploadHeaders: up.Headers, ExpiresAt: up.ExpiresAt,
		}, nil
	case errors.Is(err, ErrInvalidKind):
		return api.CreateMediaUpload400JSONResponse{Code: "invalid_request", Message: "kind is post, logo or cover"}, nil
	case errors.Is(err, ErrOwnerOnly):
		return api.CreateMediaUpload403JSONResponse(errOwnerOnly), nil
	case errors.Is(err, ErrInvalidType):
		return api.CreateMediaUpload422JSONResponse(errBadType), nil
	case errors.Is(err, ErrInvalidSize):
		return api.CreateMediaUpload422JSONResponse(errBadSize), nil
	case errors.Is(err, storage.ErrUnavailable):
		return api.CreateMediaUpload503JSONResponse(errUnavailable), nil
	}
	return nil, err
}

// CompleteMediaUpload checks the file arrived and queues its variants.
func (h *Handler) CompleteMediaUpload(ctx context.Context, req api.CompleteMediaUploadRequestObject) (api.CompleteMediaUploadResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.CompleteMediaUpload401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.CompleteMediaUpload403JSONResponse(errNoActiveStudio), nil
	}
	if inactiveGuest(p) {
		return api.CompleteMediaUpload404JSONResponse(errNotFound), nil
	}
	m, err := h.svc.Complete(ctx, p, req.MediaId)
	switch {
	case err == nil:
		return api.CompleteMediaUpload202JSONResponse(toAPI(m)), nil
	case errors.Is(err, ErrNotFound):
		return api.CompleteMediaUpload404JSONResponse(errNotFound), nil
	case errors.Is(err, ErrIncomplete):
		return api.CompleteMediaUpload422JSONResponse(errIncomplete), nil
	}
	return nil, err
}

// GetMedia returns one media.
func (h *Handler) GetMedia(ctx context.Context, req api.GetMediaRequestObject) (api.GetMediaResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetMedia401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetMedia403JSONResponse(errNoActiveStudio), nil
	}
	if inactiveGuest(p) {
		return api.GetMedia404JSONResponse(errNotFound), nil
	}
	m, err := h.svc.Get(ctx, p, req.MediaId)
	if errors.Is(err, ErrNotFound) {
		return api.GetMedia404JSONResponse(errNotFound), nil
	}
	if err != nil {
		return nil, err
	}
	return api.GetMedia200JSONResponse(toAPI(m)), nil
}

// GetMediaFile streams one variant; the generated response closes the reader.
func (h *Handler) GetMediaFile(ctx context.Context, req api.GetMediaFileRequestObject) (api.GetMediaFileResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetMediaFile401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetMediaFile403JSONResponse(errNoActiveStudio), nil
	}
	match := fileName.FindStringSubmatch(req.File)
	if match == nil || inactiveGuest(p) {
		return api.GetMediaFile404JSONResponse(errNotFound), nil
	}
	width, _ := strconv.Atoi(match[1]) // at most five digits
	ext := match[2]
	rc, obj, err := h.svc.OpenVariant(ctx, p, req.MediaId, width, ext)
	if errors.Is(err, ErrNotFound) {
		return api.GetMediaFile404JSONResponse(errNotFound), nil
	}
	if err != nil {
		return nil, err
	}
	cc := fileCacheControl
	headers := api.GetMediaFile200ResponseHeaders{CacheControl: &cc}
	if ext == "png" {
		return api.GetMediaFile200ImagepngResponse{Body: rc, Headers: headers, ContentLength: obj.Size}, nil
	}
	return api.GetMediaFile200ImagejpegResponse{Body: rc, Headers: headers, ContentLength: obj.Size}, nil
}

func toAPI(m Media) api.Media {
	out := api.Media{
		Id: m.ID, Kind: api.MediaKind(m.Kind), State: api.MediaState(m.State),
	}
	if m.FailureReason != "" {
		r := api.MediaFailureReason(m.FailureReason)
		out.FailureReason = &r
	}
	if m.Width > 0 {
		w, hgt := m.Width, m.Height
		out.Width, out.Height = &w, &hgt
	}
	out.Sources = consoleSources(m)
	return out
}

// consoleSources are m's variants at their console URLs, smallest first.
func consoleSources(m Media) []api.MediaSource {
	out := make([]api.MediaSource, 0, len(m.Variants))
	for _, v := range m.Variants {
		out = append(out, api.MediaSource{Box: v.Box, Width: v.Width, Height: v.Height, Url: media.ConsolePath(m.ID, v.Box, v.Ext)})
	}
	return out
}

var (
	errPostNotFound    = api.Error{Code: "post_not_found", Message: "no such post"}
	errNotPostArtist   = api.Error{Code: "not_post_artist", Message: "only the post's artist or the studio owner can change it"}
	errMediaNotReady   = api.Error{Code: "media_not_ready", Message: "an image is still being processed"}
	errTooManyTags     = api.Error{Code: "too_many_tags", Message: "a post has at most 10 tags"}
	errMediaNotVisible = api.Error{Code: "media_not_found", Message: "an image is not one you can use"}
	errStudioNotFound  = api.Error{Code: "studio_not_found", Message: "no such studio"}
	errInvalidCursor   = api.Error{Code: "invalid_cursor", Message: "start again from the first page"}
	errNoBody          = api.Error{Code: "invalid_request", Message: "a body is required"}
)

// publicCacheControl lets browsers and caches keep a public variant for a day. Not
// immutable: an unpublished image must stop being served within a day (ruling 4).
const publicCacheControl = "public, max-age=86400"

// postError is the answer to a post service error: its status and body, or ok false for
// an error that is not one of the service's answers.
func postError(err error) (status int, body api.Error, ok bool) {
	var field ErrInvalidField
	switch {
	case errors.Is(err, ErrPostNotFound):
		return http.StatusNotFound, errPostNotFound, true
	case errors.Is(err, ErrNotPostArtist):
		return http.StatusForbidden, errNotPostArtist, true
	case errors.Is(err, ErrMediaNotReady):
		return http.StatusUnprocessableEntity, errMediaNotReady, true
	case errors.Is(err, ErrTooManyTags):
		return http.StatusUnprocessableEntity, errTooManyTags, true
	case errors.Is(err, ErrNotFound):
		return http.StatusUnprocessableEntity, errMediaNotVisible, true
	case errors.As(err, &field):
		return http.StatusUnprocessableEntity, api.Error{Code: "invalid_" + field.Field, Message: "invalid " + strings.ReplaceAll(field.Field, "_", " ")}, true
	}
	return 0, api.Error{}, false
}

func imageInputs(in []api.PostMediaInput) []ImageInput {
	out := make([]ImageInput, 0, len(in))
	for _, m := range in {
		img := ImageInput{MediaID: m.MediaId, PhotoStyleID: m.PhotoStyleId}
		if m.Alt != nil {
			img.Alt = *m.Alt
		}
		out = append(out, img)
	}
	return out
}

// ListPosts lists the posts the caller may see.
func (h *Handler) ListPosts(ctx context.Context, req api.ListPostsRequestObject) (api.ListPostsResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.ListPosts401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.ListPosts403JSONResponse(errNoActiveStudio), nil
	}
	state := ""
	if req.Params.State != nil {
		state = string(*req.Params.State)
	}
	posts, err := h.svc.ListPosts(ctx, p, state)
	if err != nil {
		return nil, err
	}
	out := api.ListPosts200JSONResponse{Items: make([]api.Post, 0, len(posts)), Total: len(posts)}
	for i := range posts {
		out.Items = append(out.Items, postToAPI(&posts[i]))
	}
	return out, nil
}

// CreatePost creates a post by the caller.
func (h *Handler) CreatePost(ctx context.Context, req api.CreatePostRequestObject) (api.CreatePostResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.CreatePost401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.CreatePost403JSONResponse(errNoActiveStudio), nil
	}
	if req.Body == nil {
		return api.CreatePost400JSONResponse(errNoBody), nil
	}
	imgs := imageInputs(req.Body.Media)
	post, err := h.svc.CreatePost(ctx, p, PostInput{
		Title: req.Body.Title, Caption: &req.Body.Caption, Credit: req.Body.Credit,
		Images: &imgs, StyleIDs: req.Body.StyleIds, Publish: req.Body.Publish != nil && *req.Body.Publish,
	})
	if err == nil {
		return api.CreatePost201JSONResponse(postToAPI(&post)), nil
	}
	if status, body, ok := postError(err); ok && status == http.StatusUnprocessableEntity {
		return api.CreatePost422JSONResponse(body), nil
	}
	return nil, err
}

// GetPost returns one post.
func (h *Handler) GetPost(ctx context.Context, req api.GetPostRequestObject) (api.GetPostResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.GetPost401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.GetPost403JSONResponse(errNoActiveStudio), nil
	}
	if inactiveGuest(p) {
		return api.GetPost404JSONResponse(errPostNotFound), nil
	}
	post, err := h.svc.GetPost(ctx, p, req.PostId)
	if errors.Is(err, ErrPostNotFound) {
		return api.GetPost404JSONResponse(errPostNotFound), nil
	}
	if err != nil {
		return nil, err
	}
	return api.GetPost200JSONResponse(postToAPI(&post)), nil
}

// UpdatePost changes a post's text or images.
func (h *Handler) UpdatePost(ctx context.Context, req api.UpdatePostRequestObject) (api.UpdatePostResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.UpdatePost401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.UpdatePost403JSONResponse(errNoActiveStudio), nil
	}
	if inactiveGuest(p) {
		return api.UpdatePost404JSONResponse(errPostNotFound), nil
	}
	if req.Body == nil {
		return api.UpdatePost400JSONResponse(errNoBody), nil
	}
	in := PostInput{Title: req.Body.Title, Caption: req.Body.Caption, Credit: req.Body.Credit, StyleIDs: req.Body.StyleIds}
	if req.Body.Media != nil {
		imgs := imageInputs(*req.Body.Media)
		in.Images = &imgs
	}
	post, err := h.svc.UpdatePost(ctx, p, req.PostId, in)
	if err == nil {
		return api.UpdatePost200JSONResponse(postToAPI(&post)), nil
	}
	switch status, body, ok := postError(err); {
	case !ok:
		return nil, err
	case status == http.StatusNotFound:
		return api.UpdatePost404JSONResponse(body), nil
	case status == http.StatusForbidden:
		return api.UpdatePost403JSONResponse(body), nil
	default:
		return api.UpdatePost422JSONResponse(body), nil
	}
}

// PublishPost publishes a post.
func (h *Handler) PublishPost(ctx context.Context, req api.PublishPostRequestObject) (api.PublishPostResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.PublishPost401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.PublishPost403JSONResponse(errNoActiveStudio), nil
	}
	if inactiveGuest(p) {
		return api.PublishPost404JSONResponse(errPostNotFound), nil
	}
	post, err := h.svc.PublishPost(ctx, p, req.PostId)
	if err == nil {
		return api.PublishPost200JSONResponse(postToAPI(&post)), nil
	}
	switch status, body, ok := postError(err); {
	case !ok:
		return nil, err
	case status == http.StatusNotFound:
		return api.PublishPost404JSONResponse(body), nil
	case status == http.StatusForbidden:
		return api.PublishPost403JSONResponse(body), nil
	default:
		return api.PublishPost422JSONResponse(body), nil
	}
}

// UnpublishPost takes a post off the studio's page.
func (h *Handler) UnpublishPost(ctx context.Context, req api.UnpublishPostRequestObject) (api.UnpublishPostResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.UnpublishPost401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.UnpublishPost403JSONResponse(errNoActiveStudio), nil
	}
	if inactiveGuest(p) {
		return api.UnpublishPost404JSONResponse(errPostNotFound), nil
	}
	post, err := h.svc.UnpublishPost(ctx, p, req.PostId)
	switch {
	case err == nil:
		return api.UnpublishPost200JSONResponse(postToAPI(&post)), nil
	case errors.Is(err, ErrPostNotFound):
		return api.UnpublishPost404JSONResponse(errPostNotFound), nil
	case errors.Is(err, ErrNotPostArtist):
		return api.UnpublishPost403JSONResponse(errNotPostArtist), nil
	}
	return nil, err
}

// DeletePost deletes a post and its images.
func (h *Handler) DeletePost(ctx context.Context, req api.DeletePostRequestObject) (api.DeletePostResponseObject, error) {
	p, signedIn, hasStudio := principal(ctx)
	if !signedIn {
		return api.DeletePost401JSONResponse(errUnauthenticated), nil
	}
	if !hasStudio {
		return api.DeletePost403JSONResponse(errNoActiveStudio), nil
	}
	if inactiveGuest(p) {
		return api.DeletePost404JSONResponse(errPostNotFound), nil
	}
	err := h.svc.DeletePost(ctx, p, req.PostId)
	switch {
	case err == nil:
		return api.DeletePost204Response{}, nil
	case errors.Is(err, ErrPostNotFound):
		return api.DeletePost404JSONResponse(errPostNotFound), nil
	case errors.Is(err, ErrNotPostArtist):
		return api.DeletePost403JSONResponse(errNotPostArtist), nil
	}
	return nil, err
}

// ListPublicPosts is a page of a studio's published posts.
func (h *Handler) ListPublicPosts(ctx context.Context, req api.ListPublicPostsRequestObject) (api.ListPublicPostsResponseObject, error) {
	var in PublicQuery
	if req.Params.Cursor != nil {
		in.Cursor = *req.Params.Cursor
	}
	if req.Params.Tag != nil {
		in.Tags = *req.Params.Tag
	}
	if req.Params.Sort != nil {
		in.Sort = string(*req.Params.Sort)
	}
	if req.Params.Limit != nil {
		in.Limit = *req.Params.Limit
	}
	page, err := h.svc.ListPublicPosts(ctx, req.Slug, in)
	switch {
	case errors.Is(err, ErrInvalidCursor):
		return api.ListPublicPosts400JSONResponse(errInvalidCursor), nil
	case errors.Is(err, ErrStudioNotFound):
		return api.ListPublicPosts404JSONResponse(errStudioNotFound), nil
	case err != nil:
		return nil, err
	}
	out := api.ListPublicPosts200JSONResponse{
		Items:      make([]api.PublicPost, 0, len(page.Posts)),
		Applied:    make([]api.PublicStyle, 0, len(page.Applied)),
		Sort:       page.Sort,
		Filterable: page.Filterable,
	}
	for i := range page.Posts {
		out.Items = append(out.Items, publicPostToAPI(&page.Posts[i]))
	}
	for _, st := range page.Applied {
		out.Applied = append(out.Applied, api.PublicStyle{Id: st.ID, Name: st.Name})
	}
	if page.Next != "" {
		out.NextCursor = &page.Next
	}
	return out, nil
}

// ListPublicTags is the facets of a studio's public filter.
func (h *Handler) ListPublicTags(ctx context.Context, req api.ListPublicTagsRequestObject) (api.ListPublicTagsResponseObject, error) {
	groups, err := h.svc.ListPublicTags(ctx, req.Slug)
	switch {
	case errors.Is(err, ErrStudioNotFound):
		return api.ListPublicTags404JSONResponse(errStudioNotFound), nil
	case err != nil:
		return nil, err
	}
	out := api.ListPublicTags200JSONResponse{Groups: make([]api.PublicTagGroup, 0, len(groups))}
	for _, g := range groups {
		ag := api.PublicTagGroup{Id: g.ID, Name: optional(g.Name), Target: api.PublicTagGroupTargetPost, Values: make([]api.PublicTagValue, 0, len(g.Values))}
		if g.Photo {
			ag.Target = api.PublicTagGroupTargetPhoto
		}
		for _, v := range g.Values {
			ag.Values = append(ag.Values, api.PublicTagValue{Id: v.ID, Name: v.Name, Count: v.Count})
		}
		out.Groups = append(out.Groups, ag)
	}
	return out, nil
}

// GetPublicPost is one published post of a studio.
func (h *Handler) GetPublicPost(ctx context.Context, req api.GetPublicPostRequestObject) (api.GetPublicPostResponseObject, error) {
	// A malformed id is a post no studio has; the slug is still resolved first, so an
	// unknown studio says so.
	id, _ := parseID(req.PostId)
	post, err := h.svc.GetPublicPost(ctx, req.Slug, id)
	switch {
	case errors.Is(err, ErrStudioNotFound):
		return api.GetPublicPost404JSONResponse(errStudioNotFound), nil
	case errors.Is(err, ErrPostNotFound):
		return api.GetPublicPost404JSONResponse(errPostNotFound), nil
	case err != nil:
		return nil, err
	}
	return api.GetPublicPost200JSONResponse(publicPostToAPI(&post)), nil
}

// GetPublicMedia streams one variant of a studio's public image, or the Instagram copy of a
// photo in a published post (media.RenditionFile); the generated response
// closes the reader. Every refusal is the same 404, whatever its reason.
func (h *Handler) GetPublicMedia(ctx context.Context, req api.GetPublicMediaRequestObject) (api.GetPublicMediaResponseObject, error) {
	match := fileName.FindStringSubmatch(req.File)
	isRendition := req.File == media.RenditionFile
	id, ok := parseID(req.MediaId)
	if (match == nil && !isRendition) || !ok {
		return api.GetPublicMedia404JSONResponse(errNotFound), nil
	}
	var current func(string) bool
	if req.Params.IfNoneMatch != nil {
		current = func(etag string) bool { return etagMatches(*req.Params.IfNoneMatch, quoteETag(etag)) }
	}
	var (
		rc  io.ReadCloser
		obj storage.Object
		err error
	)
	ext := "jpg"
	if isRendition {
		rc, obj, err = h.svc.OpenPublicRendition(ctx, req.Slug, id, current)
	} else {
		width, _ := strconv.Atoi(match[1]) // at most five digits
		ext = match[2]
		rc, obj, err = h.svc.OpenPublicMedia(ctx, req.Slug, id, width, ext, current)
	}
	if errors.Is(err, ErrNotFound) {
		return api.GetPublicMedia404JSONResponse(errNotFound), nil
	}
	if err != nil {
		return nil, err
	}
	cc := publicCacheControl
	var etag *string
	if obj.ETag != "" {
		e := quoteETag(obj.ETag)
		etag = &e
	}
	if rc == nil {
		return api.GetPublicMedia304Response{Headers: api.GetPublicMedia304ResponseHeaders{CacheControl: &cc, ETag: etag}}, nil
	}
	headers := api.GetPublicMedia200ResponseHeaders{CacheControl: &cc, ETag: etag}
	if ext == "png" {
		return api.GetPublicMedia200ImagepngResponse{Body: rc, Headers: headers, ContentLength: obj.Size}, nil
	}
	return api.GetPublicMedia200ImagejpegResponse{Body: rc, Headers: headers, ContentLength: obj.Size}, nil
}

// parseID reads a media or post id from a path; a malformed one is just not found
// (uuid.Nil and false).
func parseID(s string) (uuid.UUID, bool) {
	id, err := uuid.Parse(s)
	return id, err == nil
}

// quoteETag is the store's ETag as an HTTP entity tag: quoted, once.
func quoteETag(etag string) string {
	if strings.HasPrefix(etag, `"`) && strings.HasSuffix(etag, `"`) && len(etag) >= 2 {
		return etag
	}
	return `"` + etag + `"`
}

// etagMatches reports whether an If-None-Match header names etag: "*", or a list of tags
// compared weakly (RFC 9110, 13.1.2).
func etagMatches(header, etag string) bool {
	for tag := range strings.SplitSeq(header, ",") {
		tag = strings.TrimSpace(tag)
		if tag == "*" || strings.TrimPrefix(tag, "W/") == etag {
			return true
		}
	}
	return false
}

func postToAPI(p *Post) api.Post {
	out := api.Post{
		Id: p.ID, Caption: p.Caption, State: api.PostState(p.State), PublishedAt: p.PublishedAt,
		ArtistUserId: p.ArtistUserID, Media: make([]api.PostMedia, 0, len(p.Images)),
		Title: optional(p.Title), Credit: optional(p.Credit),
		StyleIds: append(make([]uuid.UUID, 0, len(p.StyleIDs)), p.StyleIDs...),
	}
	for i := range p.Images {
		img := &p.Images[i]
		pm := api.PostMedia{
			MediaId: img.ID, Alt: optional(img.Alt), PhotoStyleId: img.PhotoStyleID, State: api.PostMediaState(img.State), Sources: consoleSources(img.Media),
		}
		if img.Width > 0 {
			w, hgt := img.Width, img.Height
			pm.Width, pm.Height = &w, &hgt
		}
		out.Media = append(out.Media, pm)
	}
	return out
}

func publicPostToAPI(p *PublicPost) api.PublicPost {
	out := api.PublicPost{
		Id: p.ID, Caption: p.Caption, PublishedAt: p.PublishedAt, Title: optional(p.Title), Credit: optional(p.Credit),
		Images: make([]api.PublicImage, 0, len(p.Images)),
		Styles: make([]api.PublicStyle, 0, len(p.Styles)), Cover: p.Cover,
	}
	for _, st := range p.Styles {
		out.Styles = append(out.Styles, api.PublicStyle{Id: st.ID, Name: st.Name})
	}
	for _, img := range p.Images {
		pi := api.PublicImage{Width: img.Width, Height: img.Height, Alt: img.Alt, Sources: make([]api.MediaSource, 0, len(img.Sources))}
		for _, src := range img.Sources {
			pi.Sources = append(pi.Sources, api.MediaSource{Box: src.Box, Width: src.Width, Height: src.Height, Url: src.URL})
		}
		if img.Tag != nil {
			pi.Tag = &api.PublicStyle{Id: img.Tag.ID, Name: img.Tag.Name}
		}
		out.Images = append(out.Images, pi)
	}
	return out
}

// optional is s, or nil when s is empty.
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
