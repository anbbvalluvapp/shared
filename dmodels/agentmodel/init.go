package agentmodel

import (
	"reflect"
	"valluvapp/shared"
)

func init() {
	shared.RegisterModelTypes(
		MODULE_NAME,
		reflect.TypeFor[Conversation](),
		reflect.TypeFor[PromptAndResponse](),
		reflect.TypeFor[ToolExecutionDetail](),
	)
}
