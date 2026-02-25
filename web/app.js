document.addEventListener('DOMContentLoaded', () => {
    loadChats();

    document.getElementById('searchInput').addEventListener('input', (e) => {
        loadChats(e.target.value);
    });
});

let currentJID = null;

async function loadChats(query = '') {
    const chatList = document.getElementById('chatList');
    try {
        const res = await fetch(`/api/chats?q=${encodeURIComponent(query)}`);
        const chats = await res.json();

        chatList.innerHTML = '';
        if (!chats || chats.length === 0) {
            chatList.innerHTML = '<div style="padding: 20px; text-align: center; color: var(--text-secondary);">No chats found</div>';
            return;
        }

        chats.forEach(chat => {
            const el = document.createElement('div');
            el.className = 'chat-item';
            if (chat.JID === currentJID) el.classList.add('active');

            const date = new Date(chat.LastMessageTS);
            const timeStr = date.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });

            const name = chat.Name || chat.JID.split('@')[0];

            el.innerHTML = `
                <div class="chat-item-avatar">
                    <i class="fas fa-user-circle"></i>
                </div>
                <div class="chat-item-info">
                    <div class="chat-item-header">
                        <span class="chat-name">${escapeHTML(name)}</span>
                        <span class="chat-time">${timeStr}</span>
                    </div>
                    <div class="chat-last-msg">${chat.Kind === 'group' ? 'Group' : 'Direct Message'}</div>
                </div>
            `;

            el.addEventListener('click', () => selectChat(chat, el));
            chatList.appendChild(el);
        });
    } catch (err) {
        console.error('Failed to load chats:', err);
        chatList.innerHTML = '<div style="padding: 20px; color: red;">Error loading chats</div>';
    }
}

async function selectChat(chat, el) {
    // Update active highlight
    document.querySelectorAll('.chat-item').forEach(i => i.classList.remove('active'));
    if (el) el.classList.add('active');

    currentJID = chat.JID;
    const name = chat.Name || chat.JID.split('@')[0];

    document.getElementById('emptyState').style.display = 'none';
    const activeChat = document.getElementById('activeChat');
    activeChat.style.display = 'flex';

    document.getElementById('currentChatName').textContent = name;
    document.getElementById('currentChatJID').textContent = chat.JID;

    // Reset messages and show loader
    const msgList = document.getElementById('messageList');
    msgList.innerHTML = '';
    document.getElementById('messageLoading').style.display = 'block';

    try {
        const res = await fetch(`/api/messages?chat=${encodeURIComponent(chat.JID)}&limit=100`);
        const messages = await res.json();

        document.getElementById('messageLoading').style.display = 'none';

        if (!messages || messages.length === 0) {
            msgList.innerHTML = '<div style="text-align: center; padding: 20px; color: var(--text-secondary);">No messages in this chat</div>';
            return;
        }

        messages.forEach(msg => {
            const bubble = document.createElement('div');
            const isMe = msg.FromMe;
            bubble.className = `msg ${isMe ? 'msg-out' : 'msg-in'}`;

            const d = new Date(msg.Timestamp);
            const timeStr = d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });

            let content = msg.Text || msg.DisplayText;
            if (!content && msg.MediaType) {
                content = `<em>Sent a ${msg.MediaType}</em>`;
            }

            bubble.innerHTML = `
                <div class="msg-text">${escapeHTML(content)}</div>
                <div class="msg-meta">${timeStr}</div>
            `;
            msgList.appendChild(bubble);
        });

        // Scroll to bottom
        const messageArea = document.getElementById('messageArea');
        messageArea.scrollTop = messageArea.scrollHeight;
    } catch (err) {
        console.error('Failed to load messages:', err);
        document.getElementById('messageLoading').style.display = 'none';
        msgList.innerHTML = '<div style="color: red; padding: 20px;">Failed to load messages</div>';
    }
}

function escapeHTML(str) {
    if (!str) return '';
    return str.replace(/[&<>'"]/g,
        tag => ({
            '&': '&amp;',
            '<': '&lt;',
            '>': '&gt;',
            "'": '&#39;',
            '"': '&quot;'
        }[tag])
    );
}
