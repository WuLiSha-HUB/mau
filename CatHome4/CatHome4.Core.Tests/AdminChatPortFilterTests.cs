using CatHome4.Admin;
using Xunit;

namespace CatHome4.Core.Tests
{
    /// <summary>
    /// A461 对话端口指令过滤派生哨兵——IsChatPortInputAllowed 由分发表 ChatPortAllowed 声明派生。
    /// </summary>
    public class AdminChatPortFilterTests
    {
        /// <summary>
        /// 放行族——对话输入 + 聊天页自用指令（Chat / cat.pause / cat.continue / session.new / session.rollback / note.* / delay.*）。
        /// </summary>
        [Theory]
        [InlineData("Chat hello")]
        [InlineData("cat.pause")]
        [InlineData("cat.continue")]
        [InlineData("session.new")]
        [InlineData("session.new hi")]
        [InlineData("session.rollback 123")]
        [InlineData("note.start")]
        [InlineData("note.add 一条")]
        [InlineData("delay.add|90|喝水")]
        [InlineData("delay.addat|1900000000000|x")]
        [InlineData("delay.set|1|1900000000000")]
        [InlineData("delay.cancel|1")]
        [InlineData("delay.loop|1|0")]
        public void ChatOwnedCommands_Allowed(string line)
        {
            Assert.True(AdminService.IsChatPortInputAllowed(line));
        }

        /// <summary>
        /// 拒绝族——管理指令（含 A461 漏拦族与白名单前缀洞回归）。
        /// </summary>
        [Theory]
        [InlineData("cat.info")]
        [InlineData("cat.cfg.set 639 abc 1")]
        [InlineData("cat.pause 639249925591864296")]
        [InlineData("cat.continue 639249925591864296")]
        [InlineData("catcfg.apply majordomo")]
        [InlineData("session clear")]
        [InlineData("session count")]
        [InlineData("reload TextCat")]
        [InlineData("delay.list")]
        public void ManagedCommands_Denied(string line)
        {
            Assert.False(AdminService.IsChatPortInputAllowed(line));
        }

        /// <summary>
        /// 未识别指令拒（白名单语义）；空行放行——交给分发器回「指令未识别」。
        /// </summary>
        [Fact]
        public void UnknownAndEmpty()
        {
            Assert.False(AdminService.IsChatPortInputAllowed("some unknown line"));
            Assert.True(AdminService.IsChatPortInputAllowed(""));
            Assert.True(AdminService.IsChatPortInputAllowed(null));
        }
    }
}
