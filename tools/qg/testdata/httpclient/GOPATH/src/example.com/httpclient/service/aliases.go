package service

import h "net/http"

type ClientAlias = h.Client
type PointerAlias = *h.Client

type DefinedClient h.Client

var AliasValue = ClientAlias{} // want `QG-609`

var AliasPointer = &ClientAlias{} // want `QG-609`

var AliasNew = new(ClientAlias) // want `QG-609`

var AliasPointerNew = new(PointerAlias)

var DefinedValue = DefinedClient{}

var DefinedPointer = &DefinedClient{}

var AliasConversion = (*h.Client)(nil)
