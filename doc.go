// Package serrors provides errors that carry structured context.
//
// The context that explains a failure is known deep in the call stack: the row
// that was missing, the user it belonged to, the attempt that timed out. The
// decision to emit a log record belongs at the boundary, where the request is
// finished and its outcome is known. Between those two points the context has
// to survive as data. Formatting it into a message with fmt.Errorf loses it:
// the boundary receives a sentence, and a log pipeline cannot index a sentence.
//
// A StructuredError holds the operation that failed, the cause, and a slice of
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
//		logger.Error("request failed", slog.Any("error", err))
//	}
//
// which records:
//
//	{"level":"ERROR","msg":"request failed","error":{"component":"user-service","op":"getUserProfile","cause":{"user_id":42,"op":"readUserFromDB","cause":"sql: no rows in result set"}}}
//
// Building the context costs nothing when the record is dropped: slog resolves
// a LogValuer only for records the handler accepts.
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
// At a boundary the error in hand is often not a *StructuredError, having been
// wrapped once more on the way out. Handing it to slog directly flattens it
// back to a message, so pass it through [Value], which renders any error on
// these same terms:
//
//	logger.Error("request failed", slog.Any("error", serrors.Value(err)))
//
// The keys the package emits itself, "op", "cause" and "via", are reserved. A
// caller attribute using one of them is re-keyed rather than dropped; see
// [StructuredError.LogValue]. [Attrs] returns that same record flattened into
// a slice, keys joined along the path by ".", for callers that need it
// somewhere other than a log record.
//
// StructuredError wraps in the usual way, so [errors.Is], [errors.As] and
// [errors.Unwrap] work as expected, including through [errors.Join]. The type
// is built from interfaces the standard library already defines, and adds none
// of its own.
package serrors
