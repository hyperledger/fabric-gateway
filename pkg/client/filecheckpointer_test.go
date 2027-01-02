// Copyright IBM Corp. All Rights Reserved.
// SPDX-License-Identifier: Apache-2.0

package client

import (
	"encoding/json"
	"os"
	"path"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFileCheckpointer(t *testing.T) {
	tempDir := t.TempDir()

	newCheckpointer := func(t *testing.T) (*FileCheckpointer, string) {
		fileName := NonExistentFileName(t, tempDir)
		checkpointer, err := NewFileCheckpointer(fileName)
		require.NoError(t, err)

		return checkpointer, fileName
	}

	t.Run("state is persisted", func(t *testing.T) {
		expected, fileName := newCheckpointer(t)
		defer expected.Close()

		err := expected.CheckpointTransaction(uint64(1), "TRANSACTION_ID")
		require.NoError(t, err)

		actual, err := NewFileCheckpointer(fileName)
		require.NoError(t, err, "NewFileCheckpointer")
		defer actual.Close()

		require.Equal(t, uint64(1), actual.BlockNumber())
		require.Equal(t, "TRANSACTION_ID", actual.TransactionID())
	})

	t.Run("block number zero is persisted correctly", func(t *testing.T) {
		expected, fileName := newCheckpointer(t)
		defer expected.Close()

		actual, err := NewFileCheckpointer(fileName)
		require.NoError(t, err, "NewFileCheckpointer")
		defer actual.Close()

		require.Equal(t, uint64(0), actual.BlockNumber())
		require.Empty(t, actual.TransactionID())
	})

	t.Run("error reading invalid checkpoint JSON from file", func(t *testing.T) {
		type BadState struct {
			BlockNumber   string `json:"blockNumber"` // Wrong data type
			TransactionID string `json:"transactionId"`
		}

		fileName := NonExistentFileName(t, tempDir)

		data, err := json.Marshal(&BadState{})
		require.NoError(t, err, "Marshal")
		require.NoError(t, os.WriteFile(fileName, data, 0600), "WriteFile")

		_, err = NewFileCheckpointer(fileName)

		require.Error(t, err)
		require.Contains(t, err.Error(), "blockNumber")
	})

	t.Run("error reading non-JSON file", func(t *testing.T) {
		file, err := os.CreateTemp(tempDir, "test")
		require.NoError(t, err, "CreateTemp")

		_, err = file.WriteString("I AM NOT JSON DATA")
		require.NoError(t, err, "WriteString")
		require.NoError(t, file.Close(), "Close")

		checkpointer, err := NewFileCheckpointer(file.Name())

		require.Error(t, err)
		require.Nil(t, checkpointer)
	})

	t.Run("error checkpointing to non-writable file location", func(t *testing.T) {
		checkpointer, err := NewFileCheckpointer(path.Join(tempDir, "NON_EXISTENT_DIR", "FILE"))

		require.Error(t, err)
		require.Nil(t, checkpointer)
	})

	t.Run("file is closed after error reading non-JSON file", func(t *testing.T) {
		fileName := NonExistentFileName(t, tempDir)
		require.NoError(t, os.WriteFile(fileName, []byte("I AM NOT JSON DATA"), 0600), "WriteFile")

		checkpointer, err := newFileCheckpointer(fileName)

		require.Error(t, err)
		require.NotNil(t, checkpointer)
		_, statErr := checkpointer.file.Stat()
		require.ErrorIs(t, statErr, os.ErrClosed)
	})

	t.Run("file is closed after error reading invalid checkpoint JSON from file", func(t *testing.T) {
		fileName := NonExistentFileName(t, tempDir)
		require.NoError(t, os.WriteFile(fileName, []byte(`{"blockNumber":"1"}`), 0600), "WriteFile")

		checkpointer, err := newFileCheckpointer(fileName)

		require.Error(t, err)
		require.NotNil(t, checkpointer)
		_, statErr := checkpointer.file.Stat()
		require.ErrorIs(t, statErr, os.ErrClosed)
	})

	t.Run("file is open after successful creation", func(t *testing.T) {
		checkpointer, err := newFileCheckpointer(NonExistentFileName(t, tempDir))
		require.NoError(t, err)
		t.Cleanup(func() { _ = checkpointer.Close() })

		_, statErr := checkpointer.file.Stat()
		require.NoError(t, statErr)
	})
}
