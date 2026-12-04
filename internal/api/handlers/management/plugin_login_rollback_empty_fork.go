package management

import (
	"context"
	"strings"

	"github.com/router-for-me/CLIProxyAPI/v8/internal/misc"
	sdkAuth "github.com/router-for-me/CLIProxyAPI/v8/sdk/auth"
	log "github.com/sirupsen/logrus"
)

// A zero-byte backup still represents an existing file. Leave nonempty and
// absent backups to the common rollback path and use the same safe disk writer.
func (h *Handler) restoreOverwrittenPluginRecordFork(ctx context.Context, rb savedPluginRecordRollback, diskPath string) {
	diskPath = strings.TrimSpace(diskPath)
	if diskPath != "" && rb.existedOnDisk && len(rb.prevDiskBytes) == 0 {
		targetPath, err := resolvePluginRollbackTargetPath(diskPath)
		if err == nil {
			err = misc.WriteFileAtomic(targetPath, rb.prevDiskBytes, 0o600)
		}
		if err != nil {
			log.WithError(err).WithField("path", diskPath).Warn("failed to restore overwritten plugin auth token")
		}
		if h == nil {
			return
		}
		if _, isFileStore := h.tokenStoreWithBaseDir().(*sdkAuth.FileTokenStore); isFileStore {
			return
		}
	}
	h.restoreOverwrittenPluginRecord(ctx, rb, diskPath)
}
