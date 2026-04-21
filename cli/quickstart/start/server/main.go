package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"sync"

	todov1 "github.com/bufbuild/buf-examples/server/gen/todo/v1"
	"github.com/bufbuild/buf-examples/server/gen/todo/v1/todov1connect"
	"github.com/rs/cors"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const address = "localhost:8090"

func main() {
	svc := &todoServiceServer{
		todos: make(map[string]*todov1.Todo),
	}

	mux := http.NewServeMux()
	path, handler := todov1connect.NewTodoServiceHandler(svc)
	mux.Handle(path, handler)

	corsHandler := cors.New(cors.Options{
		AllowedOrigins: []string{"http://localhost:5173"},
		AllowedMethods: []string{"GET", "POST"},
		AllowedHeaders: []string{"Content-Type", "Connect-Protocol-Version", "Connect-Timeout-Ms"},
	}).Handler(mux)

	fmt.Println("... Listening on", address)
	log.Fatal(http.ListenAndServe(address, h2c.NewHandler(corsHandler, &http2.Server{})))
}

type todoServiceServer struct {
	todov1connect.UnimplementedTodoServiceHandler
	mu          sync.Mutex
	todos       map[string]*todov1.Todo
	nextID      int
	nextComment int
}

func (s *todoServiceServer) nextTodoID() string {
	s.nextID++
	return fmt.Sprintf("%d", s.nextID)
}

func (s *todoServiceServer) nextCommentID() string {
	s.nextComment++
	return fmt.Sprintf("c%d", s.nextComment)
}

// ── Core CRUD ─────────────────────────────────────────────────────────────────

func (s *todoServiceServer) ListTodos(_ context.Context, req *todov1.ListTodosRequest) (*todov1.ListTodosResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var filtered []*todov1.Todo
	for _, t := range s.todos {
		if matchesFilter(t, req.GetFilter()) {
			filtered = append(filtered, t)
		}
	}

	total := int32(len(filtered))
	page := req.GetPage()
	if page != nil {
		offset := int(page.Offset)
		limit := int(page.Limit)
		if offset > len(filtered) {
			offset = len(filtered)
		}
		filtered = filtered[offset:]
		if limit > 0 && limit < len(filtered) {
			filtered = filtered[:limit]
		}
	}

	return &todov1.ListTodosResponse{Todos: filtered, Total: total}, nil
}

func matchesFilter(t *todov1.Todo, f *todov1.TodoFilter) bool {
	if f == nil {
		return true
	}
	if len(f.Statuses) > 0 && !containsStatus(f.Statuses, t.Status) {
		return false
	}
	if len(f.Priorities) > 0 && !containsPriority(f.Priorities, t.Priority) {
		return false
	}
	// f.Assignee is optional (*string) — use GetAssignee() which returns "" if nil
	if f.GetAssignee() != "" && t.GetAssignee() != f.GetAssignee() {
		return false
	}
	if len(f.LabelNames) > 0 {
		labelSet := make(map[string]bool)
		for _, l := range t.Labels {
			labelSet[l.Name] = true
		}
		for _, name := range f.LabelNames {
			if !labelSet[name] {
				return false
			}
		}
	}
	return true
}

func containsStatus(ss []todov1.Status, s todov1.Status) bool {
	for _, v := range ss {
		if v == s {
			return true
		}
	}
	return false
}

func containsPriority(ps []todov1.Priority, p todov1.Priority) bool {
	for _, v := range ps {
		if v == p {
			return true
		}
	}
	return false
}

func (s *todoServiceServer) GetTodo(_ context.Context, req *todov1.GetTodoRequest) (*todov1.GetTodoResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.todos[req.GetId()]
	if !ok {
		return nil, fmt.Errorf("todo %q not found", req.GetId())
	}
	return &todov1.GetTodoResponse{Todo: t}, nil
}

func (s *todoServiceServer) CreateTodo(_ context.Context, req *todov1.CreateTodoRequest) (*todov1.CreateTodoResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := timestamppb.Now()
	id := s.nextTodoID()

	priority := req.GetPriority()
	if priority == todov1.Priority_PRIORITY_UNSPECIFIED {
		priority = todov1.Priority_PRIORITY_MEDIUM
	}

	todo := &todov1.Todo{
		Id:       id,
		Title:    req.GetTitle(),
		Status:   todov1.Status_STATUS_PENDING,
		Priority: priority,
		Labels:   req.GetLabels(),
		Metadata: req.GetMetadata(),
		DueAt:    req.GetDueAt(),
		// optional fields (*string) — copy the pointer directly, nil if not provided
		Description: req.Description,
		Assignee:    req.Assignee,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if todo.Metadata == nil {
		todo.Metadata = make(map[string]string)
	}

	s.todos[id] = todo
	return &todov1.CreateTodoResponse{Todo: todo}, nil
}

func (s *todoServiceServer) UpdateTodo(_ context.Context, req *todov1.UpdateTodoRequest) (*todov1.UpdateTodoResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	t, ok := s.todos[req.GetId()]
	if !ok {
		return nil, fmt.Errorf("todo %q not found", req.GetId())
	}

	if req.Title != nil {
		t.Title = req.GetTitle()
	}
	// optional fields: only update when the pointer is non-nil (field was explicitly set)
	if req.Description != nil {
		t.Description = req.Description
	}
	if req.GetPriority() != todov1.Priority_PRIORITY_UNSPECIFIED {
		t.Priority = req.GetPriority()
	}
	if req.GetStatus() != todov1.Status_STATUS_UNSPECIFIED {
		t.Status = req.GetStatus()
		t.Done = req.GetStatus() == todov1.Status_STATUS_DONE
	}
	if len(req.GetLabels()) > 0 {
		t.Labels = req.GetLabels()
	}
	if req.Assignee != nil {
		t.Assignee = req.Assignee
	}
	if req.GetDueAt() != nil {
		t.DueAt = req.GetDueAt()
	}
	if req.Rating != nil {
		t.Rating = proto.Int32(req.GetRating())
	}
	for k, v := range req.GetMetadata() {
		if t.Metadata == nil {
			t.Metadata = make(map[string]string)
		}
		t.Metadata[k] = v
	}
	t.UpdatedAt = timestamppb.Now()

	return &todov1.UpdateTodoResponse{Todo: t}, nil
}

func (s *todoServiceServer) ToggleTodo(_ context.Context, req *todov1.ToggleTodoRequest) (*todov1.ToggleTodoResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	t, ok := s.todos[req.GetId()]
	if !ok {
		return nil, fmt.Errorf("todo %q not found", req.GetId())
	}

	t.Done = !t.Done
	if t.Done {
		t.Status = todov1.Status_STATUS_DONE
	} else {
		t.Status = todov1.Status_STATUS_PENDING
	}
	t.UpdatedAt = timestamppb.Now()

	return &todov1.ToggleTodoResponse{Todo: t}, nil
}

func (s *todoServiceServer) DeleteTodo(_ context.Context, req *todov1.DeleteTodoRequest) (*todov1.DeleteTodoResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.todos, req.GetId())
	return &todov1.DeleteTodoResponse{}, nil
}

// ── Comments ──────────────────────────────────────────────────────────────────

func (s *todoServiceServer) AddComment(_ context.Context, req *todov1.AddCommentRequest) (*todov1.AddCommentResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	t, ok := s.todos[req.GetTodoId()]
	if !ok {
		return nil, fmt.Errorf("todo %q not found", req.GetTodoId())
	}

	comment := &todov1.Comment{
		Id:        s.nextCommentID(),
		Author:    req.GetAuthor(),
		Body:      req.GetBody(),
		Rating:    req.Rating, // optional *int32 — nil if not provided
		CreatedAt: timestamppb.Now(),
	}
	t.Comments = append(t.Comments, comment)
	t.UpdatedAt = timestamppb.Now()

	return &todov1.AddCommentResponse{Comment: comment}, nil
}

func (s *todoServiceServer) ListComments(_ context.Context, req *todov1.ListCommentsRequest) (*todov1.ListCommentsResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	t, ok := s.todos[req.GetTodoId()]
	if !ok {
		return nil, fmt.Errorf("todo %q not found", req.GetTodoId())
	}

	return &todov1.ListCommentsResponse{Comments: t.Comments}, nil
}

// ── Rich metadata operations ──────────────────────────────────────────────────

func (s *todoServiceServer) SetRating(_ context.Context, req *todov1.SetRatingRequest) (*todov1.SetRatingResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	t, ok := s.todos[req.GetTodoId()]
	if !ok {
		return nil, fmt.Errorf("todo %q not found", req.GetTodoId())
	}

	t.Rating = proto.Int32(req.GetRating())
	t.UpdatedAt = timestamppb.Now()

	return &todov1.SetRatingResponse{Todo: t}, nil
}

func (s *todoServiceServer) AddLabel(_ context.Context, req *todov1.AddLabelRequest) (*todov1.AddLabelResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	t, ok := s.todos[req.GetTodoId()]
	if !ok {
		return nil, fmt.Errorf("todo %q not found", req.GetTodoId())
	}

	label := req.GetLabel()
	for i, l := range t.Labels {
		if l.Name == label.Name {
			t.Labels[i] = label
			t.UpdatedAt = timestamppb.Now()
			return &todov1.AddLabelResponse{Todo: t}, nil
		}
	}
	t.Labels = append(t.Labels, label)
	t.UpdatedAt = timestamppb.Now()

	return &todov1.AddLabelResponse{Todo: t}, nil
}

func (s *todoServiceServer) SetProgress(_ context.Context, req *todov1.SetProgressRequest) (*todov1.SetProgressResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	t, ok := s.todos[req.GetTodoId()]
	if !ok {
		return nil, fmt.Errorf("todo %q not found", req.GetTodoId())
	}

	switch p := req.GetProgress().(type) {
	case *todov1.SetProgressRequest_PercentComplete:
		t.ProgressDetail = &todov1.Todo_PercentComplete{PercentComplete: p.PercentComplete}
		if p.PercentComplete > 0 && t.Status == todov1.Status_STATUS_PENDING {
			t.Status = todov1.Status_STATUS_IN_PROGRESS
		}
	case *todov1.SetProgressRequest_CompletionNote:
		t.ProgressDetail = &todov1.Todo_CompletionNote{CompletionNote: p.CompletionNote}
	}
	t.UpdatedAt = timestamppb.Now()

	return &todov1.SetProgressResponse{Todo: t}, nil
}
