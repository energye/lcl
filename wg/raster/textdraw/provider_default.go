package textdraw

// defaultMaskProvider 返回平台默认字形后端（由平台服务经
// SetDefaultMaskProvider 注入；Windows 为 DirectWrite，其余平台待
// CoreText/FreeType 后端落地）。
//
// 为什么默认槽与显式槽分离：显式注入（SetMaskProvider）供容器/真窗覆盖；
// 测试用例临时换 fake 后端后 SetMaskProvider(nil) 必须能回落到平台默认，
// 而不是"无后端"（那是静默掉字）。
func defaultMaskProvider() MaskProvider { return defaultProvider }
