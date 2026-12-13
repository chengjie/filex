package main

import (
	"testing"
	"time"

	"github.com/brf-tech/filex/backend/pkg/pluginkit/wire"
	"github.com/stretchr/testify/require"
)

func TestFeedSearchPaginationAndRevokedOpen(t *testing.T) {
	read := func(q wire.ActivityQuery) (wire.ActivityPage, error) {
		require.Equal(t, "design", q.Search)
		require.Zero(t, q.BeforeID)
		return wire.ActivityPage{Items: []wire.ActivityItem{{ID: 10, Event: "file.uploaded", Path: "main://design/a.txt", Folder: "main://design", Name: "a.txt", Actor: "张三", ActorID: 3, At: time.Now()}}, BeforeID: 10}, nil
	}
	s, err := render(&wire.ViewEventInput{Event: "change", State: map[string]any{"before_id": 100}, Data: map[string]any{"values": map[string]any{"search": "design"}}}, read)
	require.NoError(t, err)
	require.Equal(t, int64(10), s.State["next"])
	s, err = render(&wire.ViewEventInput{Event: "action", ActionID: "open", State: s.State, Data: map[string]any{"row_id": "10"}}, read)
	require.NoError(t, err)
	require.Equal(t, "main://design/a.txt", s.Open.Path)
	s, err = render(&wire.ViewEventInput{Event: "action", ActionID: "open", State: s.State, Data: map[string]any{"row_id": "10"}}, func(wire.ActivityQuery) (wire.ActivityPage, error) { return wire.ActivityPage{}, nil })
	require.NoError(t, err)
	require.Nil(t, s.Open)
	require.NotEmpty(t, s.Toast)
}

func TestFolderNavigationRechecksEvents(t *testing.T) {
	for _, folder := range []string{"main://design", "main://"} {
		in := &wire.ViewEventInput{ActionID: "folder", Data: map[string]any{"row_id": "10"}}
		s, err := render(in, func(wire.ActivityQuery) (wire.ActivityPage, error) {
			return wire.ActivityPage{Items: []wire.ActivityItem{{ID: 10, Folder: folder, Path: "main://design/a.jpg"}}}, nil
		})
		require.NoError(t, err)
		if folder == "main://" {
			require.Equal(t, folder, s.Open.Path)
		} else {
			require.Equal(t, folder+"/", s.Open.Path)
		}
		s, err = render(in, func(wire.ActivityQuery) (wire.ActivityPage, error) { return wire.ActivityPage{}, nil })
		require.NoError(t, err)
		require.Nil(t, s.Open)
	}
}

func TestOpenKeepsSearchBeforeDebouncedChange(t *testing.T) {
	s, err := render(&wire.ViewEventInput{ActionID: "open", State: map[string]any{"search": "old", "before_id": 50}, Data: map[string]any{"row_id": "10", "values": map[string]any{"search": "picture"}}}, func(q wire.ActivityQuery) (wire.ActivityPage, error) {
		require.Equal(t, "picture", q.Search)
		require.Zero(t, q.BeforeID)
		return wire.ActivityPage{Items: []wire.ActivityItem{{ID: 10, Path: "main://picture.png"}}}, nil
	})
	require.NoError(t, err)
	require.Equal(t, "picture", s.State["search"])
	require.Equal(t, "main://picture.png", s.Open.Path)
}

func TestInfiniteFeedCursorAndLabels(t *testing.T) {
	s, err := render(&wire.ViewEventInput{Event: "action", ActionID: "older", State: map[string]any{"next": 30}}, func(q wire.ActivityQuery) (wire.ActivityPage, error) {
		require.Equal(t, int64(30), q.BeforeID)
		return wire.ActivityPage{}, nil
	})
	require.NoError(t, err)
	require.Empty(t, s.Actions)
	require.NotEmpty(t, s.State["pagination_labels"])
	require.Equal(t, int64(0), s.State["next"])
}
