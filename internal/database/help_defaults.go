package database

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"v/internal/database/repository"
)

// Import once. An administrator may subsequently edit, unpublish or delete any guide.
func seedHelpArticles(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		marker := repository.Setting{Key: "help_guides_v1", Value: "1"}
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&marker)
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		guides := []repository.HelpArticle{
			{Category: "getting-started", Slug: "first-connection", Title: "第一次使用：从登录到验证连接", Tags: "入门,订阅,节点", IsFeatured: true, Content: `<p>准备好一个有效账户和一台安装了客户端的设备。第一次连接可按以下顺序检查。</p><ol><li>打开仪表板，等待数据加载完成。确认套餐在有效期内，剩余流量足够，可用节点数大于零。</li><li>进入“客户端下载”，选择当前系统，按对应教程安装客户端。</li><li>打开“订阅管理”，选择匹配的格式。一键导入未打开客户端时，复制订阅链接，在客户端中新建远程订阅。</li><li>更新订阅，选中一个节点，开启连接并访问常用网页。若网页打不开，先换一个节点对照。</li></ol><p>订阅地址包含个人凭据，请勿公开分享。导入失败时先检查格式，不要反复重置链接。</p>`},
			{Category: "account", Slug: "account-and-devices", Title: "如何辨认在线设备和处理陌生连接", Tags: "账户,设备,密码,IP", Content: `<p>在线设备按来源 IP 汇总。代理编号代表连接使用的代理，同一编号可出现在不同设备上。</p><ol><li>在个人设置中核对 IP、地区和最后活动时间。切换 Wi-Fi 和移动网络可能产生不同记录。</li><li>在待确认的设备上暂停连接，稍后刷新列表，观察对应记录是否变化。共用网络的设备也可能共享 IP。</li><li>确认存在陌生连接后再踢出对应 IP。若怀疑订阅地址已泄露，请重置链接，并在自己的所有客户端重新导入。</li></ol><p>忘记密码时从登录页选择“忘记密码”，填写注册邮箱。未收到邮件先检查垃圾箱和邮箱拼写。不要把验证码或重置链接发给他人。</p>`},
			{Category: "account", Slug: "telegram-notices", Title: "绑定 Telegram 并开启通知", Tags: "Telegram,通知,Chat ID", Content: `<p>打开个人设置中的“通知设置”，确认页面展示的机器人用户名。若没有入口，请先向管理员核实，避免误用同名机器人。</p><ol><li>打开本站机器人，点击开始或发送 /start。</li><li>使用你和机器人私聊的数字 Chat ID。可在 Telegram Desktop 的个人资料 JSON 导出文件中查找 personal_information 下的 user_id。不要上传导出文件。</li><li>填写数字 ID 并绑定，检查是否收到验证消息，再开启 Telegram 通知并保存偏好。</li></ol><p>收不到消息时检查是否已屏蔽机器人及账号是否正确。普通用户无需填写 Bot Token。</p>`},
			{Category: "connection", Slug: "connection-check", Title: "节点超时、延迟波动或网页无法打开怎么办", Tags: "连接,超时,IPv6,回退", IsFeatured: true, Content: `<p>先断开客户端，确认本地网络可以正常访问网页，再恢复连接。记录测试时间和实际连接的节点名称。</p><ol><li>仅一个节点异常时，选择其他节点访问同一个网页。测速结果正常也要核对网页实际加载情况。</li><li>若当前网络限制 UDP，尝试订阅中的 VLESS 备用线路。若只有 IPv6 不通，可在客户端支持时对照测试 IPv4。</li><li>所有节点都失败时，检查订阅是否到期、流量是否耗尽、设备是否达到限制，并更新订阅。</li></ol><p>出现证书错误请检查系统时间并联系支持，不要关闭证书验证。提交工单可附客户端版本、网络类型及脱敏错误截图。</p>`},
			{Category: "subscription", Slug: "subscription-refresh", Title: "更新订阅、选择格式与更换泄露的链接", Tags: "订阅,刷新,重置", Content: `<p>普通更新只需刷新已有远程订阅，原地址可以继续使用。</p><ol><li>在订阅管理中按客户端选择格式。Clash Verge Rev 可选 Clash Meta/Mihomo，Shadowrocket 可选对应格式。旧版 Clash 格式不支持 VLESS。</li><li>在客户端订阅列表更新，核对节点名称和数量。若只出现部分节点，请确认客户端支持相应协议。</li><li>更换设备时，在新设备重新导入当前地址即可。链接泄露时才需要重置，随后应在所有设备替换旧地址。</li></ol><p>暂停订阅和重置链接是两项不同操作。暂停前请阅读确认窗口的影响说明。</p>`},
			{Category: "payment", Slug: "payment-and-orders", Title: "核对订单、余额扣款与套餐到期时间", Tags: "订单,余额,支付", Content: `<p>进入“我的订单”，按状态查找订单。筛选无结果时切回“全部”，按订单号核对。</p><ol><li>订单支付截止时间是本次下单的付款期限。套餐到期时间请查看仪表板或订阅管理。</li><li>余额支付可在“我的余额”的消费记录中核对订单号和扣款金额。若使用优惠券，请同时检查原价和优惠金额。</li><li>付款后状态未更新时，先查询支付结果并刷新订单，不要重复付款。</li></ol><p>若仍未到账，请提交订单号、付款时间、金额及脱敏凭证。请勿发送银行卡完整号码、支付密码或短信验证码。</p>`},
			{Category: "clients", Slug: "client-import", Title: "在 iPhone 和 Mac 上导入订阅", Tags: "Shadowrocket,Clash Verge Rev,Apple Silicon", IsFeatured: true, Content: `<h2>iPhone · Shadowrocket</h2><p>在订阅管理中选择 Shadowrocket，复制地址，在客户端新增订阅并更新。选中节点后再连接。需要自动切换时，在全局路由中开启“启用回退”，并核对首页显示的实际连接节点。</p><h2>Mac · Clash Verge Rev</h2><p>从苹果菜单打开“关于本机”。M 系列芯片选 arm64 或 aarch64 的 .dmg，Intel 处理器选 x64。安装后在订阅管理选择 Clash Meta/Mihomo，将链接粘贴到客户端的订阅页，导入并启用该配置。</p><p>一键导入没有响应时可手动粘贴链接。需要其他平台的步骤，请打开“客户端下载”选择对应系统。</p>`},
		}
		for i := range guides {
			guides[i].IsPublished = true
		}
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "slug"}}, DoNothing: true}).Create(&guides).Error
	})
}
