# serrors overview

serrors lets Go programs return the details of a failure as searchable
fields. The caller can still recognise the original error and decide
whether to log it.

## Introduction

The code closest to a failure often has the best information about
what went wrong. It knows which item it was processing and which
operation failed. The code that called it knows something different.
It knows whether a retry worked, whether the failure was expected and
whether anyone needs to hear about it.

Logging at the point of failure can produce a record for a problem
the program recovers from. Waiting until the outcome is known avoids
that noise, but important details can be buried in the error message
by the time it reaches the caller.

serrors lets each function attach what it knows to the error it
returns. A number stays a number as the error travels through
the program. The caller can handle a known
cause using Go's standard error matching and, when a failure needs
attention, produce a single record with the context collected along
the way.

## Why carry fields on an error?

A field has a name you can act on. You can search logs by a numeric
identifier, remove an email address wherever that field occurs or
send selected details to a tracing system. If the same information
is embedded in prose, every consumer has to know how the message
was worded.

You can apply one policy to the records that pass through a logging
handler. Your application still chooses which values to collect and
what each destination may receive. Returning a structured error
doesn't write a log, start a trace or publish data to a client.

## When to adapt the design

If callers only need to recognise a failure, an ordinary Go error
may be enough. Use serrors when they also need data about that
particular occurrence. The package keeps each operation's fields
together and nests its cause underneath. If your organisation already
requires a different layout, the same Go interfaces can support a
representation tailored to your system.

Tedla Brandsema explains the motivation and the trade-offs in
[Structured Errors in Go](https://tedla.dev/writing/articles/structured-errors-in-go.html).

## Where to go next

- [Quickstart](learn.md) shows how to identify a rejected row in an import while keeping the cause available to the caller.
- [Architecture](architecture.md) follows an error from the function that creates it to the code that decides what to emit.
- [Cookbook](cookbook.md) covers retries, multiple failures, redaction and public responses.
- [API reference](reference.md) explains what each call returns, how the fields are named and where information can be lost.
- [Behaviour before v0.2](behaviour-before.md) helps you recognise records written by the earlier API.
