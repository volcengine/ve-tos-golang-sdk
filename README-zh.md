# 火山引擎对象存储服务 Golang SDK

## 安装 SDK

SDK 支持 Go 1.13+ 版本. 运行 `go version`查看你的 Go 版本。

- 使用`go get`安装 Go SDK
  ```shell
    go get -u github.com/volcengine/ve-tos-golang-sdk/v2
  ```

## 从 v0.x/1.x 升级到 v2

更新 import path 以升级到 v2：

- 更新前
  ```go
  import "github.com/volcengine/ve-tos-golang-sdk/tos"
  ```
- 更新后
  ```go
  import "github.com/volcengine/ve-tos-golang-sdk/v2/tos"
  ```

你也可以使用一些像 [mod](https://github.com/marwan-at-work/mod) 这样的开源工具来完成这件事。 以下代码展示如何使用 mod 快速升级到v2：

```shell
go install github.com/marwan-at-work/mod/cmd/mod@latest
cd your/project/dir
mod upgrade --mod-name=github.com/volcengine/ve-tos-golang-sdk
```

## 使用 TOS Go SDK

- Import
  ```go
  import "github.com/volcengine/ve-tos-golang-sdk/v2/tos"
  ```
- 创建一个 TosClient
  ```go
   var (
      accessKey  = "your access key"
      secretKey  = "your secret key"
      endpoint   = "your endpoint"
      region     = "your region"
   )
   client, err := tos.NewClientV2(endpoint, tos.WithRegion(region),
   tos.WithCredentials(tos.NewStaticCredentials(accessKey, secretKey)))
  ```
- 更多例子，请查看 example/ 文件夹



## 融合接入点管控与桶独立域名

13 个 CAP 管控接口直接使用 `ClientV2`，在各 Input 中显式传 `AccountID`，通过独立 control endpoint 请求。
支持创建、查询、分页列举、删除，以及资源、IPRule、解析、对象集、自定义 endpoint 和归属 token 配置。
创建元数据后分步提交配置，PUT 成功不代表异步处理完成；Get 查询 `Status`、`Available` 和可选 `Failure`。
List 的 `MaxResult` 在线上对应 `maxResult`，`NextToken` 对应 `nextToken`。
资源配置输入是 `ResourceType`，Get 返回 `Resource`。归属 token 方法不要求 CAP 已存在。

查询 CAP 并确认可用后，将返回的 `DomainResolution.BucketEndpointTemplate` 作为数据面 endpoint：

```go
client, err := tos.NewClientV2(
    "https://{bucket}-bucket-c1fc1c31e59cb468.tos-ap.cn-beijing.volces.com",
    tos.WithRegion("cn-beijing"),
    tos.WithCredentials(tos.NewStaticCredentials(ak, sk)),
    tos.WithBucketCAPDomain(true),
)
if err != nil { /* handle error */ }
// Bucket 仍传真实桶名；实际 Host 为 photos-prod-bucket-c1fc1c31e59cb468.tos-ap.cn-beijing.volces.com。
result, err := client.GetObjectV2(ctx, &tos.GetObjectV2Input{Bucket: "photos-prod", Key: "dir/a.txt"})
// 处理 err，读取并关闭 result.Content；使用完成后 client.Close()。
```

开关默认关闭，与 `WithCustomDomain(true)` 互斥。只使用 TOS 模板，不使用 `S3BucketEndpointTemplate`。
模板必须包含且仅包含一个 `{bucket}`，填充后 DNS label 不得超过 63 字节。请求和预签名 URL 在签名前展开模板，
Policy URL 使用同一个地址规则，表单上传签名中的 bucket 条件仍使用真实桶名。
不新增专用 CAP client，不自动查询或选择 CAP，不需要数据面额外传 AccountID。

`RefreshEndpointRegion(newTemplate, "")` 可以更新模板，模式保持不变；校验失败返回 false，原配置不变。
新创建的请求使用新 endpoint，已构造请求及其重试保留原地址。复合上传、复制期间应避免刷新 endpoint。
管控接口继续使用 control endpoint，不受 CAP 模板影响。

复制保留现有共享 client 行为：CopyObject 发往目标桶 CAP 域名，复制源请求头仍为真实源桶和对象名；
ResumableCopyObject 的源对象 HEAD 也填充当前 CAP 模板中的源桶名。
**源桶未被该 CAP 覆盖时，断点复制可能在源 HEAD 阶段失败。** 本版本保留此限制，
不增加 source_client，不自动回退普通入口。复制数据由服务端传输，SDK 只负责编排请求。

### CAP 真实环境测试

`tos/converged_access_point_test.go` 是 mock 单测；
`tos/tests/converged_access_point_test.go` 沿用 `newTestEnv`、`prepareClient`，实际访问服务端。
与其他集成测试相同，通过 `TOS_GO_SDK_AK`、`TOS_GO_SDK_SK`、
`TOS_GO_SDK_ENDPOINT`、`TOS_GO_SDK_REGION`、`TOS_GO_SDK_ACCOUNT_ID` 和
`TOS_GO_SDK_CONTROL_ENDPOINT` 配置环境，不在用例中固定地址或凭据。

```shell
go test ./tos/tests -run '^TestConvergedAccessPoint' -count=1 -v -timeout 40m
```

基础用例创建专用桶和 CAP，等待 READY，验证桶独立域名读写、列举、复制、
断点复制、预签名 URL 实际下载及 endpoint 刷新，并在结束时删除本次创建的资源。
CAP 删除会轮询到查询返回 404。账号需已开通 CAP，且服务域名能够解析到测试环境。
请使用专用测试账号；共用同一账号时，Python 和 Go 两套用例应串行运行，避免公网解析范围互相冲突。

私网子网编辑用例额外读取 `TOS_GO_SDK_CAP_VPC_ID`、`TOS_GO_SDK_CAP_SECURITY_GROUP_ID`
和 `TOS_GO_SDK_CAP_SUBNETS`，其中子网配置是包含至少两项 `ZoneId`、`SubnetId` 的 JSON 数组。
自定义 Endpoint 用例读取 `TOS_GO_SDK_CAP_CUSTOM_DOMAIN`，要求该域名未被绑定，
且测试账号已满足其备案和归属验证条件。缺少专用配置时对应用例跳过。
