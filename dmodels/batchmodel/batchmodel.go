package batchmodel

import (
	"time"
	"valluvapp/dmodels/coremodel"
	"valluvapp/shared"
)

const SCHEMA_NAME = "batch"
const MODULE_NAME = SCHEMA_NAME + shared.MODEL_SUFFIX

// BatchRun tracks per-file batch execution metadata, counts, timing, and outcome.
type BatchRun struct {
	coremodel.UpdatableEntity
	shared.HasUnique      `unique:"ExecutionId"`
	shared.HasDisplaySpec `fields:"ExecutionId,TargetModule,Status" format:"%s [%s] (%s)"`
	_                     shared.EntityComment `comment:"Tracks per-file batch processing execution, record counts, timing, and status."`

	ExecutionId   string     `attr:"execution_id,size:64,notnull" comment:"Unique identifier for this file batch execution."`
	TargetModule  string     `attr:"target_module,size:64,notnull" comment:"Target domain module processed (e.g., hcpayer, finrbank, hcprovider)."`
	FilePath      string     `attr:"file_path,size:512,notnull" comment:"Full path of the batch file processed."`
	FileName      string     `attr:"file_name,size:256,notnull" comment:"Base filename of the batch file."`
	FileHash      string     `attr:"file_hash,size:64,notnull" comment:"SHA-256 hex digest of the file for duplicate-run prevention."`
	Status        string     `attr:"status,size:32,notnull" comment:"Execution status: RUNNING, COMPLETED, PARTIAL, FAILED, INTERRUPTED."`
	TotalLines    uint64     `attr:"total_lines" comment:"Total data lines read from the file."`
	TotalRecords  uint64     `attr:"total_records" comment:"Total logical root aggregates parsed."`
	SuccessCount  uint64     `attr:"success_count" comment:"Number of logical root records persisted successfully."`
	FailCount     uint64     `attr:"fail_count" comment:"Number of logical root records that failed."`
	StartedAt     time.Time  `attr:"started_at,notnull" comment:"Timestamp when processing started (UTC)."`
	EndedAt       *time.Time `attr:"ended_at,nullable" comment:"Timestamp when processing completed (UTC)."`
	ErrorFilePath string     `attr:"error_file_path,size:512,nullable" comment:"Full path of the generated error CSV file, if any failures occurred."`
	Summary       string     `attr:"summary,size:1024,nullable" comment:"Concise summary or fatal error message for this batch run."`
}
