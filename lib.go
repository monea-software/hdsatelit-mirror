// Copyright (C) 2026 moneasoftware.com (Monea Eduard) & hdsatelit.com (HD Satelit)
// SPDX-License-Identifier: GPL-2.0-only

package main

import (
	"reflect"
	"unsafe"
)

// field is one function to be found in a library.
type field struct {
	field, name string
	to          any
}

// fieldsOf lists the functions of a structure: the name in the library is the one of the member, or the one in its `name` tag.
func fieldsOf(p any) []field {
	v := reflect.ValueOf(p).Elem()
	t := v.Type()
	var l []field
	for i := range t.NumField() {
		f := reflect.NewAt(t.Field(i).Type, unsafe.Pointer(v.Field(i).UnsafeAddr()))
		l = append(l, field{t.Field(i).Name, t.Field(i).Tag.Get("name"), f.Interface()})
	}
	return l
}
