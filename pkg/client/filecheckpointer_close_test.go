// Copyright IBM Corp. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package client

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewFileCheckpointerClosesFileOnError(t *testing.T) {
	const fdDir = "/proc/self/fd"
	if _, err := os.Stat(fdDir); err != nil {
		t.Skip("requires " + fdDir)
	}

	openCount := func(t *testing.T, name string) int {
		entries, err := os.ReadDir(fdDir)
		require.NoError(t, err)

		count := 0
		for _, entry := range entries {
			if target, err := os.Readlink(filepath.Join(fdDir, entry.Name())); err == nil && target == name {
				count++
			}
		}
		return count
	}

	t.Run("unreadable state", func(t *testing.T) {
		dir, err := filepath.EvalSymlinks(t.TempDir())
		require.NoError(t, err)
		fileName := filepath.Join(dir, "checkpoint.json")
		require.NoError(t, os.WriteFile(fileName, []byte("not json"), 0600))

		_, err = NewFileCheckpointer(fileName)

		require.Error(t, err)
		require.Zero(t, openCount(t, fileName))
	})

	t.Run("failed save", func(t *testing.T) {
		const fileName = "/dev/full" // every write fails
		if _, err := os.Stat(fileName); err != nil {
			t.Skip("requires " + fileName)
		}
		before := openCount(t, fileName)

		_, err := NewFileCheckpointer(fileName)

		require.Error(t, err)
		require.Equal(t, before, openCount(t, fileName))
	})
}
