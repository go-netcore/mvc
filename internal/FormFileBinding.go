// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"errors"
	"fmt"
	"reflect"
)
import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/form"
	"github.com/go-netcore/core/collection"
)

var (
	formFileType                   = reflect.TypeOf((*form.IFormFile)(nil)).Elem()
	formFileSliceType              = reflect.SliceOf(formFileType)
	formFileReadonlyCollectionType = reflect.TypeOf((*collection.ReadonlyCollection[form.IFormFile])(nil)).Elem()
)

// multipartFilesCleanupKey 标记当前请求已经由 MVC 解析 multipart 文件，
// 需要在 Action 及其结果执行完成后统一释放文件句柄。
type multipartFilesCleanupKey struct{}

// isFormFileBindingType 判断字段类型是否由 multipart 文件绑定器处理。
func isFormFileBindingType(typ reflect.Type) bool {
	switch typ {
	case formFileType, formFileSliceType, formFileReadonlyCollectionType:
		return true
	default:
		return false
	}
}

// hasFormFileBinding 判断结构体中是否包含 multipart 文件字段。
func hasFormFileBinding(bindings []fieldBinding) bool {
	for _, binding := range bindings {
		if isFormFileBindingType(binding.fieldType) {
			return true
		}
	}
	return false
}

// markMultipartFilesForCleanup 记录当前请求的 multipart 文件需要由 MVC 清理。
func markMultipartFilesForCleanup(context http.IHttpContext) {
	if context != nil {
		context.SetItem(multipartFilesCleanupKey{}, true)
	}
}

// bindMultipartFiles 将 multipart 文件字段绑定到结构体。
func (t *ParameterVisitor) bindMultipartFiles(
	result reflect.Value,
	bindings []fieldBinding,
	state *bindingState,
	files form.IFormFileValues,
) error {
	if files == nil {
		return errors.New("multipart form data is not available")
	}
	for _, binding := range bindings {
		if !isFormFileBindingType(binding.fieldType) {
			continue
		}
		if binding.source == "query" || binding.source == "route" {
			return fmt.Errorf("field %q has unsupported binding source %q for multipart", binding.name, binding.source)
		}

		switch binding.fieldType {
		case formFileType:
			value, err := files.GetFile(binding.name)
			if err != nil {
				if binding.required {
					return fmt.Errorf("field %q: %w", binding.name, err)
				}
				continue
			}
			if err := setParameterField(result, binding, reflect.ValueOf(value)); err != nil {
				return fmt.Errorf("field %q: %w", binding.name, err)
			}
		case formFileSliceType, formFileReadonlyCollectionType:
			values, err := files.GetFiles(binding.name)
			if err != nil {
				if binding.required {
					return fmt.Errorf("field %q: %w", binding.name, err)
				}
				continue
			}
			var value reflect.Value
			if binding.fieldType == formFileSliceType {
				value = reflect.ValueOf(values.ToArray())
			} else {
				value = reflect.ValueOf(values)
			}
			if err := setParameterField(result, binding, value); err != nil {
				return fmt.Errorf("field %q: %w", binding.name, err)
			}
		}
		state.mark(binding)
	}
	return nil
}

// releaseRequestFormFiles 释放本次请求已经解析的 multipart 文件句柄。
func releaseRequestFormFiles(context http.IHttpContext) error {
	if context == nil {
		return nil
	}
	if _, ok := context.GetItem(multipartFilesCleanupKey{}); !ok {
		return nil
	}
	context.RemoveItem(multipartFilesCleanupKey{})

	request := context.Request()
	if request == nil {
		return nil
	}
	var values form.IFormValues
	if parser, ok := request.(formParser); ok {
		task := parser.ParseFormAsync(nil)
		if task == nil {
			return errors.New("form parser returned a nil task")
		}
		task.Wait()
		if task.IsCanceled() {
			if err := taskError(task); err != nil {
				return err
			}
			return errors.New("form parsing was canceled")
		}
		if err := taskError(task); err != nil {
			return err
		}
		values = task.Result()
	} else {
		property := request.Form()
		if property == nil {
			return nil
		}
		values = property.Get()
	}
	if values == nil {
		return errors.New("form parser returned no values")
	}
	return values.RemoveAll()
}
