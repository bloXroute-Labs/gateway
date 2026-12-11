package jsonrpc

// RPCErrorCode represents an error condition while processing an RPC request
type RPCErrorCode int64

// RPCErrorCode types
const (

	// InvalidRequest - invalid request
	InvalidRequest RPCErrorCode = -32600

	// MethodNotFound - method not found
	MethodNotFound RPCErrorCode = -32601

	// InvalidParams - invalid params
	InvalidParams RPCErrorCode = -32602

	// InternalError - internal error
	InternalError RPCErrorCode = -32603

	// AccountIDError - invalid account ID
	AccountIDError RPCErrorCode = -32004

	// Blocked - blocked
	Blocked RPCErrorCode = -32001

	// InvalidFilter - a well-formed request asking for something this feed cannot serve: an
	// unknown subscription filter token, a malformed filter value, or a blockchain network the
	// endpoint does not carry. Distinct from InvalidParams, which is a request that did not decode.
	InvalidFilter RPCErrorCode = -32002

	// SlowConsumer - the server dropped a feed subscription because the client could not keep up
	// with it. The connection stays open; the client may resubscribe.
	SlowConsumer RPCErrorCode = -32005
)

// ErrorMsg is a mapping of codes to error messages
var ErrorMsg = map[RPCErrorCode]string{
	MethodNotFound: "Invalid method",
	InvalidParams:  "Invalid params",
	AccountIDError: "Invalid account ID",
	InternalError:  "Internal error",
	Blocked:        "Insufficient quota",
	InvalidFilter:  "Invalid filter",
	SlowConsumer:   "Slow consumer",
}
