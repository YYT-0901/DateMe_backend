# HTML 原型工作范围

范围：prototypes/。这是用户授权的设计评审材料，不是正式业务实现。

- 可使用明确标识的虚拟数据与浏览器模拟状态，不访问MySQL或邮件/账号/部署服务。
- 当前源码在dateme-v0.3/；HTML结构、styles.css、model.js虚拟数据/状态、app.js视图/交互为修改入口。原型文案在这些独立文件内维护，正式web页面文案仍遵循web/messages/约定。
- DateMe-v0.3.html是build.py生成的单文件交付物，不手工修改。修改源码后从项目根运行python prototypes/dateme-v0.3/build.py。
- 未确认业务细节只能标记为交互草案，不能因评审原型而自动更新为已确认需求。原型无法证明服务端鉴权、MySQL并发、真实邮件投递或跨设备同步。
- 至少运行node dateme-v0.3/check-model.cjs（工作目录prototypes/）及受影响的真实浏览器路径，检查桌面/手机布局、控制台错误和离线单文件。
- 可把用户反馈整理为需求变更，但需保留来源，不能把浏览器中的模拟操作写进正式业务库。
