package devtools

import (
	"github.com/giakiet05/vaultdeck/internal/card"
	"github.com/giakiet05/vaultdeck/internal/settings"
)

// mockVault defines a mock Obsidian vault and its synced notes.
type mockVault struct {
	Key   string
	Name  string
	Notes []mockNote
}

// mockNote is a synced note inside a mock vault.
type mockNote struct {
	Path    string
	Status  string
	Content string
}

// mockSource binds a mock vault folder or file to a mock deck.
type mockSource struct {
	VaultKey string
	Kind     string
	Path     string
}

// mockVaults defines the deterministic mock vaults and nested folders/notes created in dev mode.
var mockVaults = []mockVault{
	{
		Key:  "personal",
		Name: "Personal Knowledge Base",
		Notes: []mockNote{
			{Path: "Golang/Concurrency/Channels.md", Status: "changed", Content: "# Channels\n\nUnbuffered channels enforce synchronous handoff between sender and receiver. Buffered channels absorb temporary bursts but hide backpressure when sized arbitrarily. Sending to a nil channel blocks forever, which disables a select case dynamically."},
			{Path: "Golang/Concurrency/Context.md", Status: "new", Content: "# Context\n\nPass context.Context explicitly as the first argument to functions. Always defer cancel() returned by context.WithTimeout or context.WithCancel to prevent timer and child context leaks."},
			{Path: "Golang/Concurrency/Sync-Primitives.md", Status: "unchanged", Content: "# Sync Primitives\n\nClosing a channel happens before a receive returning zero value. sync.RWMutex permits concurrent readers or one exclusive writer. sync.WaitGroup coordinates goroutine completion."},
			{Path: "Golang/Profiling/pprof-Guide.md", Status: "new", Content: "# pprof Guide\n\nCapture CPU, heap, and goroutine profiles with net/http/pprof and inspect flamegraphs with go tool pprof."},
			{Path: "Golang/Profiling/GC-Tuning.md", Status: "unchanged", Content: "# GC Tuning\n\nUse GOMEMLIMIT alongside GOGC to bound heap usage inside containers without thrashing GC cycles."},
			{Path: "Database/PostgreSQL/MVCC-and-Vacuum.md", Status: "unchanged", Content: "# MVCC and Vacuum\n\nPostgreSQL UPDATE marks the old tuple with xmax and inserts a new tuple version. VACUUM reclaims dead tuples and updates the visibility map for index-only scans."},
			{Path: "Database/PostgreSQL/WAL-Internals.md", Status: "unchanged", Content: "# WAL Internals\n\nWrite-Ahead Logging guarantees durability and crash recovery by flushing redo records before dirty heap pages hit disk."},
			{Path: "Database/Indexes/BTree-vs-LSM.md", Status: "changed", Content: "# B-Tree vs LSM\n\nComposite B-tree indexes obey the leftmost prefix rule. Covering indexes satisfy queries without table heap lookups. Partial indexes only index rows matching a predicate."},
			{Path: "Networking/TCP/Handshake-and-Congestion.md", Status: "unchanged", Content: "# TCP Internals\n\nTCP establishes connections with SYN, SYN-ACK, ACK, uses TIME_WAIT to drain delayed segments, and reacts to packet loss with AIMD congestion control."},
			{Path: "Networking/HTTP/HTTP2-and-TLS.md", Status: "changed", Content: "# HTTP/2 and TLS\n\nHTTPS runs HTTP over TLS on port 443. HTTP/2 multiplexes concurrent streams over a single TCP connection. Reverse proxies like nginx terminate TLS and buffer slow clients."},
			{Path: "Networking/DNS/Records-and-CDN.md", Status: "new", Content: "# DNS and CDN\n\nA records map hostnames to IPv4 addresses, NS records delegate zones to authoritative nameservers, and CDNs cache responses at the edge."},
		},
	},
	{
		Key:  "work",
		Name: "Work Notes (FPT)",
		Notes: []mockNote{
			{Path: "Go-Patterns/Worker-Pool.md", Status: "unchanged", Content: "# Worker Pool\n\nSelect on ctx.Done() in every producer send and worker receive. Bound shutdown with a WaitGroup and timeout to avoid goroutine leaks."},
			{Path: "Go-Patterns/Graceful-Shutdown.md", Status: "unchanged", Content: "# Graceful Shutdown\n\nUse signal.NotifyContext for SIGINT/SIGTERM and call http.Server.Shutdown with a deadline."},
			{Path: "Kubernetes/Workloads/Probes-and-Rollouts.md", Status: "unchanged", Content: "# Probes and Rollouts\n\nReadiness probes gate Service traffic while liveness probes restart wedged containers."},
			{Path: "Kubernetes/Networking/Ingress-TLS.md", Status: "unchanged", Content: "# Ingress TLS\n\nTerminate TLS at the Ingress controller and route by host and path prefix."},
		},
	},
}

// mockDeck is one deck of mock content.
type mockDeck struct {
	Name        string
	Description string
	Sources     []mockSource
	// Cards become active and get a simulated review history.
	Cards []card.Input
	// Drafts stay waiting for approval.
	Drafts []card.Input
}

// basic builds a basic card.
func basic(front, back string, tags ...string) card.Input {
	return card.Input{Type: settings.CardBasic, Front: front, Back: back, Tags: tags}
}

// cloze builds a cloze card; front holds {{deletions}}.
func cloze(front string, tags ...string) card.Input {
	return card.Input{Type: settings.CardCloze, Front: front, Tags: tags}
}

// mcq builds a multiple-choice card.
func mcq(front string, options []string, answer int, back string, tags ...string) card.Input {
	return card.Input{Type: settings.CardMCQ, Front: front, Back: back, Data: card.Data{Options: options, AnswerIndex: &answer}, Tags: tags}
}

// challenge builds an LLM-graded challenge card.
func challenge(front, back string, rubric []string, tags ...string) card.Input {
	return card.Input{Type: settings.CardChallenge, Front: front, Back: back, Data: card.Data{Rubric: rubric}, Tags: tags}
}

// mockDecks is the fixed mock content; deck names carry a "Mock" prefix so they are easy to spot.
var mockDecks = []mockDeck{
	{
		Name:        "Mock · Go",
		Description: "Mock data: Go language and concurrency.",
		Sources: []mockSource{
			{VaultKey: "personal", Kind: "folder", Path: "Golang/Concurrency"},
			{VaultKey: "work", Kind: "file", Path: "Go-Patterns/Worker-Pool.md"},
		},
		Cards: []card.Input{
			basic("What does an unbuffered channel send block on?", "The send blocks until a receiver is ready to take the value.", "go", "concurrency"),
			basic("What is the zero value of a map in Go?", "nil; reading works, writing panics until it is made with make.", "go"),
			basic("When does a deferred call run?", "When the surrounding function returns, in last-in first-out order.", "go"),
			basic("What does context.WithTimeout return?", "A derived context that is cancelled after the timeout, plus a cancel function you must call.", "go", "context"),
			basic("Why use errors.Is instead of == for errors?", "It also matches errors wrapped with %w further down the chain.", "go", "errors"),
			cloze("A goroutine is started with the {{go}} keyword.", "go", "concurrency"),
			cloze("sync.WaitGroup waits for a collection of goroutines: call {{Add}} before starting, {{Done}} when each finishes, and {{Wait}} to block.", "go", "concurrency"),
			cloze("Slices share their {{underlying array}}, so appending may or may not affect other slices.", "go"),
			cloze("A select with a {{default}} case never blocks.", "go", "concurrency"),
			mcq("Which statement about Go interfaces is true?", []string{"Types must declare which interfaces they implement", "Interfaces are satisfied implicitly by method sets", "Interfaces can hold fields", "Only pointer types can implement interfaces"}, 1, "Go interfaces are satisfied implicitly.", "go"),
			mcq("What happens when you close an already closed channel?", []string{"Nothing", "It returns an error", "It panics", "It blocks forever"}, 2, "Closing a closed channel panics.", "go", "concurrency"),
			mcq("Which tool reports data races at runtime?", []string{"go vet", "go test -race", "gofmt", "go mod tidy"}, 1, "The race detector is enabled with -race.", "go"),
			challenge("Explain how you would stop a pool of worker goroutines cleanly when the server shuts down.",
				"Pass a context to every worker and cancel it on shutdown; workers select on ctx.Done() alongside their job channel, stop taking new jobs, finish or abandon the current one, and the server waits for them with a WaitGroup before exiting.",
				[]string{"Cancel a shared context (or close a quit channel) to signal shutdown", "Workers select on the cancellation signal while waiting for jobs", "Wait for all workers to return, e.g. with a sync.WaitGroup", "Bound the wait with a timeout so shutdown cannot hang"}, "go", "concurrency"),
			challenge("Compare buffered and unbuffered channels and when you would choose each.",
				"Unbuffered channels synchronize sender and receiver at each send, which is useful for hand-offs and signalling. Buffered channels decouple them up to the buffer size, which smooths bursts or limits concurrency, but hide back-pressure until the buffer fills.",
				[]string{"Unbuffered: send and receive happen together (synchronization)", "Buffered: sends only block when the buffer is full", "Buffered channels can act as semaphores or absorb bursts", "Buffers can hide slow consumers until they fill up"}, "go", "concurrency"),
			challenge("Why should a library return errors instead of calling log.Fatal or panic?",
				"Only the caller knows whether an error is fatal. Returning a wrapped error lets callers retry, report or degrade, while log.Fatal exits the whole process and skips deferred cleanup.",
				[]string{"The caller decides how to handle the error", "log.Fatal exits the process and skips deferred functions", "Wrapping with context keeps the error useful", "panic is for programmer bugs, not expected failures"}, "go", "errors"),
		},
		Drafts: []card.Input{
			basic("What does go mod tidy do?", "Adds missing and removes unused module requirements in go.mod and go.sum.", "go", "tooling"),
			cloze("The {{GOMAXPROCS}} setting limits how many OS threads run Go code at once.", "go"),
		},
	},
	{
		Name:        "Mock · Databases",
		Description: "Mock data: SQL, indexes and transactions.",
		Sources: []mockSource{
			{VaultKey: "personal", Kind: "folder", Path: "Database/PostgreSQL"},
			{VaultKey: "personal", Kind: "file", Path: "Database/Indexes/BTree-vs-LSM.md"},
		},
		Cards: []card.Input{
			basic("What does the A in ACID stand for, and what does it guarantee?", "Atomicity: a transaction applies completely or not at all.", "db", "transactions"),
			basic("What is a covering index?", "An index that contains every column a query needs, so the table itself is not read.", "db", "indexes"),
			basic("What problem does a phantom read describe?", "Re-running a range query in one transaction returns new rows inserted by another transaction.", "db", "transactions"),
			basic("Why can an index slow down writes?", "Every insert, update or delete must also update each index on the table.", "db", "indexes"),
			basic("What does EXPLAIN ANALYZE show in PostgreSQL?", "The executed query plan with real row counts and timings for each node.", "db", "postgres"),
			cloze("PostgreSQL's default isolation level is {{Read Committed}}.", "db", "postgres"),
			cloze("A {{foreign key}} constraint keeps references between tables valid.", "db"),
			cloze("In PostgreSQL, {{VACUUM}} reclaims space from dead row versions left by MVCC.", "db", "postgres"),
			cloze("A query filtering on the second column of a composite index usually cannot use it, because B-tree indexes are sorted by the {{leftmost}} column first.", "db", "indexes"),
			mcq("Which isolation level prevents non-repeatable reads but may allow phantoms in the SQL standard?", []string{"Read Uncommitted", "Read Committed", "Repeatable Read", "Serializable"}, 2, "Repeatable Read prevents non-repeatable reads.", "db", "transactions"),
			mcq("Which join returns all rows from the left table even without a match?", []string{"INNER JOIN", "LEFT JOIN", "CROSS JOIN", "SEMI JOIN"}, 1, "LEFT JOIN keeps unmatched left rows with NULLs.", "db", "sql"),
			mcq("What does a partial index index?", []string{"Only some columns", "Only rows matching a WHERE condition", "Only the first N rows", "Only NULL values"}, 1, "A partial index covers rows that satisfy its predicate.", "db", "indexes"),
			challenge("Explain how you would add a NOT NULL column to a large, busy PostgreSQL table without downtime.",
				"Add the column as nullable (or with a constant default, which is metadata-only in modern PostgreSQL), backfill existing rows in small batches, add a NOT VALID check constraint and validate it, then set NOT NULL, which can use the validated constraint.",
				[]string{"Add the column without forcing a full table rewrite", "Backfill existing rows in small batches", "Validate the constraint separately to avoid a long lock", "Deploy application changes so new writes fill the column"}, "db", "migrations"),
			challenge("When would you denormalize a schema, and what does it cost you?",
				"Denormalize when read performance matters more than write simplicity, e.g. to avoid expensive joins on hot paths. The cost is duplicated data that must be kept consistent through triggers, application code or background jobs, plus more storage and more complex writes.",
				[]string{"Motivation: faster reads or fewer joins on hot paths", "Cost: duplicated data can become inconsistent", "Needs a mechanism to keep copies in sync", "Writes become more complex or slower"}, "db", "design"),
			challenge("Describe optimistic versus pessimistic locking.",
				"Pessimistic locking takes a lock (e.g. SELECT ... FOR UPDATE) before changing data so others wait. Optimistic locking lets everyone proceed and checks a version column at write time, retrying if someone else changed the row first. Optimistic suits low contention, pessimistic suits high contention.",
				[]string{"Pessimistic: lock first, others wait", "Optimistic: detect conflicts at write time, e.g. with a version column", "Optimistic requires retry handling", "Choice depends on how often conflicts happen"}, "db", "transactions"),
		},
		Drafts: []card.Input{
			basic("What is a materialized view?", "A view whose result is stored and must be refreshed to see new data.", "db", "postgres"),
		},
	},
	{
		Name:        "Mock · Networking",
		Description: "Mock data: TCP/IP, HTTP and DNS.",
		Sources: []mockSource{
			{VaultKey: "personal", Kind: "folder", Path: "Networking"},
		},
		Cards: []card.Input{
			basic("What are the three steps of the TCP handshake?", "SYN, SYN-ACK, ACK.", "network", "tcp"),
			basic("What is the difference between TCP and UDP?", "TCP is connection-oriented with ordered, reliable delivery; UDP sends independent datagrams without delivery guarantees.", "network"),
			basic("What does a DNS A record map?", "A hostname to an IPv4 address.", "network", "dns"),
			basic("What does HTTP status 429 mean?", "Too Many Requests: the client is being rate limited.", "network", "http"),
			basic("What is the purpose of the TIME_WAIT state?", "It lets delayed packets of a closed TCP connection expire before the port pair is reused.", "network", "tcp"),
			cloze("HTTPS runs HTTP over {{TLS}}.", "network", "http"),
			cloze("A /24 IPv4 subnet has {{256}} addresses.", "network"),
			cloze("HTTP/2 sends many requests over one connection using {{multiplexing}}.", "network", "http"),
			cloze("{{NAT}} lets many private addresses share one public IPv4 address.", "network"),
			mcq("Which port does HTTPS use by default?", []string{"80", "443", "8080", "22"}, 1, "HTTPS defaults to port 443.", "network", "http"),
			mcq("Which HTTP method is idempotent?", []string{"POST", "PUT", "PATCH", "CONNECT"}, 1, "PUT is idempotent: repeating it has the same effect.", "network", "http"),
			mcq("Which layer of the OSI model does IP belong to?", []string{"Data link", "Network", "Transport", "Session"}, 1, "IP is a network layer protocol.", "network"),
			challenge("Walk through what happens when you type a URL into the browser and press Enter.",
				"The browser resolves the hostname with DNS, opens a TCP connection to the server (and does a TLS handshake for HTTPS), sends an HTTP request, receives the response, then parses the HTML and fetches further resources before rendering.",
				[]string{"DNS resolution of the hostname", "TCP connection, plus TLS handshake for HTTPS", "HTTP request and response", "Parsing and rendering, with further resource requests"}, "network"),
			challenge("Why do reverse proxies like nginx sit in front of application servers?",
				"They terminate TLS, serve static files, balance load across instances, buffer slow clients, and add caching, compression and rate limiting, so the application servers stay simple and protected.",
				[]string{"TLS termination", "Load balancing across instances", "Buffering slow clients or serving static files", "Cross-cutting features such as caching, compression or rate limiting"}, "network", "http"),
			challenge("Explain how TCP congestion control reacts to packet loss.",
				"TCP treats loss as a congestion signal: it shrinks the congestion window (multiplicative decrease), then grows it again slowly (additive increase), using slow start at the beginning or after timeouts and fast retransmit and recovery for duplicate ACKs.",
				[]string{"Loss is treated as a sign of congestion", "The congestion window is reduced", "The window grows back gradually (AIMD)", "Slow start and fast retransmit/recovery handle different loss cases"}, "network", "tcp"),
		},
		Drafts: []card.Input{
			mcq("Which record type delegates a DNS zone to name servers?", []string{"A", "CNAME", "NS", "TXT"}, 2, "NS records name the authoritative servers.", "network", "dns"),
			basic("What is a CDN?", "A network of edge servers that cache content close to users.", "network"),
		},
	},
}
