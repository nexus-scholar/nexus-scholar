// These fixtures are produced by the Go test in tests/feature/js_contracts_test.go.
// Regenerate after an intentional wire change with:
//   UPDATE_CONTRACTS=1 go test ./tests/feature -run JSContracts
// tsc fails if a fixture no longer matches the hand-written types in api.ts.
import fixtures from './contracts.json';

import type { Draft, Preview, Readback, Receipt, RestoreInspection, RestoreStatus, Workspace } from './api';

export const workspaceContract: Workspace = fixtures.workspace;
export const draftContract: Draft = fixtures.draft;
export const previewContract: Preview = fixtures.preview;
export const receiptContract: Receipt = fixtures.confirmation;
export const protocolContract: Readback = fixtures.protocol;
export const restoreInspectionContract: RestoreInspection = fixtures.restore_inspection;
export const restoreStatusContract: RestoreStatus = fixtures.restore_status;
