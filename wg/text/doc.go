// Package text 是文本子系统：字体解析、度量、断行、整形与排版计算。
//
// 平台语义由吸收进本库的 typesetting 承担（07-TEXT-ENGINE.md）：
// fontscan 做字体索引/匹配，harfbuzz 做 shaping 与字体度量，UAX #14
// segmenter 做断行。本包不画字、不含任何平台分支；平台只通过
// PlatformInputs 提供 UI 字体族名、DPI 缩放与字体索引缓存目录。
//
// 依赖：geom + 内嵌 typesetting。
package text
