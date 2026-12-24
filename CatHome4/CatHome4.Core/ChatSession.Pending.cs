using System;
using System.Collections.Generic;

namespace CH4
{
    /// <summary>
    /// 宿主会话实体——待处理消息队列落盘分部（A232 · 2026-10-12）。
    /// 语义：**入队即物化**（PostUserMessage 受理后落盘）· **消费即移除**（TakeAllPendingByTime 取出后重写）·
    ///   **构造时加载**（跨宿主重启保留——原 A72「停机态丢弃在途消息」对人工队列已退役；sys 队列仍丢弃）。
    /// 落盘面：Data/runtime/pending_&lt;catKey&gt;.json（与 delays.json 同区；每猫一文件——无跨猫读改写竞争）。
    /// 空目录（未 Configure）= 仅内存（测试 / 裸部署兜底）；异常不抛，记 ERR/WARN 出声（失败必须可见）。
    /// A488（R3d）——路径解析 / 文件读写归 SessionPersistence；本分部只管队列状态装载与落盘触发。
    /// </summary>
    internal sealed partial class ChatSession
    {
        /// <summary>已加载标志——首次加载后置位（防重复入队）。</summary>
        private bool _pendingLoaded;

        /// <summary>
        /// 从磁盘加载本会话待处理消息（SetCatKey 首次设 key 时调用）——按落盘序入队，序号计数器续接（防回退重号）。
        /// 文件缺失静默跳过；损坏记 WARN 出声（按空队列处理，不抛）；重复调用零动作（_pendingLoaded 守卫）。
        /// </summary>
        private void LoadPendingFromDisk()
        {
            if (_pendingLoaded)
            {
                return;
            }
            _pendingLoaded = true;
            long maxSeq;
            List<PendingMessage> loaded = _persistence.LoadPending(out maxSeq);
            for (int i = 0; i < loaded.Count; i = i + 1)
            {
                _pending.Enqueue(loaded[i]);
            }
            if (maxSeq >= _pendingSeq)
            {
                _pendingSeq = maxSeq + 1;
            }
        }

        /// <summary>
        /// 待处理消息落盘（入队 / 消费后调用）——原子写与失败出声归 SessionPersistence（不抛）。
        /// </summary>
        private void SavePendingToDisk()
        {
            _persistence.SavePending(_pending);
        }
    }
}
