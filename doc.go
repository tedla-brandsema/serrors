// Package serrors provides errors that carry structured context.
//
// The context that explains a failure is known deep in the call stack: the row
// that was missing, the user it belonged to, the attempt that timed out. The
// decision to emit a log record belongs at the boundary, where the request is
// finished and its outcome is known. Between those two points the context has
// to survive as data. Formatting it into a message with fmt.Errorf loses it:
// the boundary receives a sentence, and a log pipeline cannot index a sentence.
//
// A StructuredError holds the operation that failed, its cause, and a slice of
// [log/slog.Attr]. It implements [log/slog.LogValuer], so a handler renders it
// as a group, and it wraps its cause as a value rather than as a string, so
// every layer keeps its own fields:
//
//	func readUserFromDB(ctx context.Context, id int) (*User, error) {
//		row := db.QueryRowContext(ctx, query, id)
//		if err := row.Scan(&u.Name); err != nil {
//			return nil, serrors.Wrap("readUserFromDB", err, slog.Int("user_id", id))
//		}
//		...
//	}
//
//	func getUserProfile(ctx context.Context, id int) (*Profile, error) {
//		u, err := readUserFromDB(ctx, id)
//		if err != nil {
//			return nil, serrors.Wrap("getUserProfile", err, slog.String("component", "user-service"))
//		}
//		...
//	}
//
//	// At the boundary:
//	if err := handle(ctx); err != nil {
//		logger.Error("request failed", slog.Any("error", serrors.Value(err)))
//	}
//
// which records:
//
//	{"level":"ERROR","msg":"request failed","error":{"component":"user-service","op":"getUserProfile","cause":{"user_id":42,"op":"readUserFromDB","cause":"sql: no rows in result set"}}}
//
// Passing a *StructuredError directly lets slog defer LogValue until a record
// is enabled. An explicit call to Value runs before the logger checks the
// level. Guard it with Logger.Enabled when that work matters.
//
// A chain rarely consists of one kind of error. Layers wrapped with fmt.Errorf
// and %w keep their structure: the package descends through wrappers it does
// not recognise until it reaches one it can render, so a structured layer is
// never hidden by an ordinary one above it. The text such a wrapper adds is
// kept too, under "via":
//
//	middle := fmt.Errorf("query layer: %w", inner)
//	{"error":{"component":"user-service","op":"getUserProfile","cause":{"via":"query layer","user_id":42,"op":"readUserFromDB","cause":"sql: no rows in result set"}}}
//
// The boundary above passes the error through [Value] rather than handing it to
// slog directly, because the error in hand there is often not a
// *StructuredError, having been wrapped once more on the way out. Handing such
// an error to slog flattens it back to a message. [Value] renders any error on
// these same terms, whatever its outermost layer is.
//
// The keys the package emits itself, "op", "cause" and "via", are reserved. A
// caller attribute using one of them is re-keyed rather than dropped; see
// [StructuredError.LogValue]. [Attrs] returns that same record flattened into a
// slice, keys joined along the path by ".", for callers that need it somewhere
// other than a log record.
//
// StructuredError wraps in the usual way, so [errors.Is], [errors.As] and
// [errors.Unwrap] work as expected. Is and As search joined branches. Unwrap
// follows a single cause and stops at a join. The type
// is built from interfaces the standard library already defines, and adds none
// of its own.
package serrors
