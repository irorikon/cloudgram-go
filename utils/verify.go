package utils

// verification rules
// 注意：utils.Verify 优先使用 json tag 作为校验 key，因此这里的 key 必须与
// 请求结构体的 json tag 保持一致，否则规则不会命中。
var (
	LoginVerify   = Rules{"username": {NotEmpty()}, "password": {NotEmpty()}}
	ChannelVerify = Rules{"channel_id": {NotEmpty()}, "channel_name": {NotEmpty()}}
)
