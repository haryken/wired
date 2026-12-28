/* Quick-action tab: one button fires one cloud intent. */
(function () {
    'use strict';

    var GROUPS = [
        {
            id: 'greet',
            vi: 'Chào hỏi',
            en: 'Greetings',
            items: [
                { id: 'hello', vi: 'Xin chào', en: 'Hello', dvi: 'Robot chào lại như khi nghe “xin chào”.', den: 'Greets you, same as saying hello.' },
                { id: 'good_morning', vi: 'Chào buổi sáng', en: 'Good morning', dvi: 'Chào buổi sáng.', den: 'Morning greeting.' },
                { id: 'good_night', vi: 'Chúc ngủ ngon', en: 'Good night', dvi: 'Chào ngủ ngắn. Chưa đưa robot đi ngủ.', den: 'Short good-night reply. Does not put him to sleep.' },
                { id: 'goodbye', vi: 'Tạm biệt', en: 'Goodbye', dvi: 'Nói tạm biệt.', den: 'Says goodbye.' },
                { id: 'good_robot', vi: 'Giỏi quá', en: 'Good robot', dvi: 'Khen robot.', den: 'Praises him.' },
                { id: 'bad_robot', vi: 'Bad robot', en: 'Bad robot', dvi: 'Mắng nhẹ, robot phản ứng bị chê.', den: 'Scolds him.' },
                { id: 'love_you', vi: 'I love you', en: 'I love you', dvi: 'Robot đáp lại lời yêu thương.', den: 'Responds to “I love you”.' }
            ]
        },
        {
            id: 'move',
            vi: 'Di chuyển',
            en: 'Move',
            items: [
                { id: 'come_here', vi: 'Lại đây', en: 'Come here', dvi: 'Tìm mặt người rồi tiến lại.', den: 'Looks for a face and drives closer.' },
                { id: 'look_at_me', vi: 'Nhìn tôi', en: 'Look at me', dvi: 'Quay mặt về phía người đang nói.', den: 'Turns toward the person.' },
                { id: 'forward', vi: 'Tiến', en: 'Forward', dvi: 'Chạy tới một đoạn ngắn.', den: 'Drives forward a short way.' },
                { id: 'backup', vi: 'Lùi', en: 'Back up', dvi: 'Lùi một đoạn ngắn.', den: 'Backs up a short way.' },
                { id: 'turn_left', vi: 'Rẽ trái', en: 'Turn left', dvi: 'Quay sang trái.', den: 'Turns left.' },
                { id: 'turn_right', vi: 'Rẽ phải', en: 'Turn right', dvi: 'Quay sang phải.', den: 'Turns right.' },
                { id: 'turn_around', vi: 'Quay lại', en: 'Turn around', dvi: 'Quay 180 độ.', den: 'Turns around.' },
                { id: 'explore', vi: 'Đi dạo', en: 'Explore', dvi: 'Bắt đầu khám phá quanh bàn.', den: 'Starts exploring.' },
                { id: 'go_home', vi: 'Về sạc', en: 'Go home', dvi: 'Tìm dock và về sạc.', den: 'Looks for the charger and docks.' },
                { id: 'sleep', vi: 'Đi ngủ', en: 'Sleep', dvi: 'Về sạc rồi ngủ.', den: 'Goes to the charger and sleeps.' }
            ]
        },
        {
            id: 'play',
            vi: 'Chơi',
            en: 'Play',
            items: [
                { id: 'dance', vi: 'Nhảy', en: 'Dance', dvi: 'Nhảy một đoạn.', den: 'Dances.' },
                { id: 'sing', vi: 'Hát', en: 'Sing', dvi: 'Hát ngẫu nhiên một bài Cozmo.', den: 'Sings a random Cozmo song.' },
                { id: 'fistbump', vi: 'Cụng tay', en: 'Fist bump', dvi: 'Giơ càng chờ bạn cụng.', den: 'Raises the lift and waits for a fist bump.' },
                { id: 'roll_cube', vi: 'Lăn khối', en: 'Roll cube', dvi: 'Cần cube trong tầm nhìn.', den: 'Needs the cube in view.' },
                { id: 'pop_a_wheelie', vi: 'Bốc đầu', en: 'Pop a wheelie', dvi: 'Cần cube. Robot dựng đầu bằng khối.', den: 'Needs the cube. Pops a wheelie on it.' },
                { id: 'pickup_cube', vi: 'Nhặt khối', en: 'Pick up cube', dvi: 'Cần cube. Nhấc khối lên.', den: 'Needs the cube. Picks it up.' },
                { id: 'fetch_cube', vi: 'Mang khối', en: 'Fetch cube', dvi: 'Cần cube. Mang khối lại gần.', den: 'Needs the cube. Brings it closer.' },
                { id: 'find_cube', vi: 'Tìm khối', en: 'Find cube', dvi: 'Quay tìm cube.', den: 'Looks around for the cube.' },
                { id: 'keepaway', vi: 'Keep away', en: 'Keep away', dvi: 'Cần cube. Chơi giữ khối.', den: 'Needs the cube. Plays keep-away.' },
                { id: 'do_a_trick', vi: 'Làm trick', en: 'Do a trick', dvi: 'Cần cube. Làm một trò với khối.', den: 'Needs the cube. Does a cube trick.' },
                { id: 'blackjack', vi: 'Blackjack', en: 'Blackjack', dvi: 'Bắt đầu ván blackjack. Trong ván trả lời yes/no.', den: 'Starts blackjack. Answer yes/no during the hand.' }
            ]
        },
        {
            id: 'shows',
            vi: 'Show',
            en: 'Shows',
            items: [
                { id: 'fireworks', vi: 'Pháo hoa', en: 'Fireworks', dvi: 'Diễn pháo hoa năm mới.', den: 'Plays the New Year fireworks show.' },
                { id: 'happy_holidays', vi: 'Happy holidays', en: 'Happy holidays', dvi: 'Lời chúc lễ ngắn.', den: 'Short holiday greeting.' },
                { id: 'firetruck', vi: 'Xe cứu hỏa', en: 'Firetruck', dvi: 'Show xe cứu hỏa kèm còi.', den: 'Firetruck show with siren.' },
                { id: 'hands_up', vi: 'Giơ tay lên', en: 'Hands up', dvi: 'Giơ càng, rồi chờ tiếng bang để né đạn.', den: 'Raises the lift, then waits for a bang to dodge.' },
                { id: 'lion_dance', vi: 'Múa lân', en: 'Lion dance', dvi: 'Mặt lân, nhảy và nhạc khoảng 30 giây.', den: 'Lion face, dance, and about 30 seconds of music.' },
                { id: 'merry_christmas', vi: 'Merry Christmas', en: 'Merry Christmas', dvi: 'Nhảy tại chỗ, mắt đổi màu và nhạc Giáng sinh.', den: 'Dances in place with Christmas eyes and music.' }
            ]
        },
        {
            id: 'wally',
            vi: 'Trò mới',
            en: 'New games',
            items: [
                { id: 'roll_dice', vi: 'Đổ xúc xắc', en: 'Roll dice', dvi: 'Lắc rồi hiện mặt xúc xắc.', den: 'Rolls and shows a die face.' },
                { id: 'flip_coin', vi: 'Tung đồng xu', en: 'Flip a coin', dvi: 'Tung xu, ra sấp hoặc ngửa.', den: 'Flips a coin, heads or tails.' },
                { id: 'rock_paper_scissors', vi: 'Oẳn tù tì', en: 'Rock paper scissors', dvi: 'Ra búa, bao hoặc kéo.', den: 'Throws rock, paper, or scissors.' },
                { id: 'high_five', vi: 'Đập tay', en: 'High five', dvi: 'Giơ càng chờ bạn đập tay.', den: 'Raises the lift and waits for a high five.' },
                { id: 'count_to_ten', vi: 'Đếm đến mười', en: 'Count to ten', dvi: 'Đếm từ 1 đến 10.', den: 'Counts from 1 to 10.' },
                { id: 'magic_8_ball', vi: 'Quả cầu tiên tri', en: 'Magic 8-ball', dvi: 'Lắc cầu rồi đưa một câu trả lời.', den: 'Shakes the ball and gives an answer.' },
                { id: 'staring_contest', vi: 'Thi nhìn', en: 'Staring contest', dvi: 'Nhìn bạn, ai chớp mắt hoặc quay đi thì thua.', den: 'Stares. Looking away or blinking loses.' },
                { id: 'play_dead', vi: 'Giả chết', en: 'Play dead', dvi: 'Ngã ra giả chết rồi tỉnh lại.', den: 'Falls over, plays dead, then gets up.' },
                { id: 'beatbox', vi: 'Beatbox', en: 'Beatbox', dvi: 'Beatbox một đoạn ngắn.', den: 'Beatboxes a short routine.' },
                { id: 'laser', vi: 'Chơi laser', en: 'Laser', dvi: 'Đuổi chấm laser nếu camera thấy.', den: 'Chases a laser dot if the camera sees one.' },
                { id: 'come_to_hand', vi: 'Lại tay tôi', en: 'Come to my hand', dvi: 'Tiến tới bàn tay đưa ra.', den: 'Drives up to an outstretched hand.' },
                { id: 'hide_and_seek', vi: 'Trốn tìm', en: 'Hide and seek', dvi: 'Đếm rồi đi tìm mặt người.', den: 'Counts, then searches for a face.' },
                { id: 'cheer', vi: 'Cổ vũ', en: 'Cheer', dvi: 'Cổ vũ, nhảy và reo.', den: 'Cheers and celebrates.' },
                { id: 'birthday', vi: 'Sinh nhật', en: 'Birthday', dvi: 'Hát và chúc mừng sinh nhật.', den: 'Sings and celebrates a birthday.' },
                { id: 'freeze', vi: 'Đứng im', en: 'Freeze', dvi: 'Đứng im một lúc rồi mới cử động lại.', den: 'Freezes, then moves again.' },
                { id: 'kiss', vi: 'Hôn', en: 'Kiss', dvi: 'Thổi một nụ hôn.', den: 'Blows a kiss.' },
                { id: 'bless_you', vi: 'Bless you', en: 'Bless you', dvi: 'Đáp lại sau khi robot hắt hơi.', den: 'Reply used after a sneeze.' },
                { id: 'boo', vi: 'Boo', en: 'Boo', dvi: 'Giật mình rồi cười, dùng khi robot đang nấc.', den: 'Startles, then laughs. Used during hiccups.' },
                { id: 'animal_dog', vi: 'Giả chó', en: 'Be a dog', dvi: 'Bắt chước chó và sủa.', den: 'Acts like a dog and barks.' },
                { id: 'animal_cat', vi: 'Giả mèo', en: 'Be a cat', dvi: 'Bắt chước mèo và kêu meo.', den: 'Acts like a cat and meows.' },
                { id: 'animal', vi: 'Giả động vật', en: 'Animal', dvi: 'Chọn ngẫu nhiên chó hoặc mèo.', den: 'Picks dog or cat at random.' },
                { id: 'workout', vi: 'Tập thể dục', en: 'Workout', dvi: 'Tập một bài ngắn.', den: 'Does a short workout.' },
                { id: 'snack', vi: 'Ăn nhẹ', en: 'Snack', dvi: 'Giả vờ ăn một món nhẹ.', den: 'Pretends to eat a snack.' },
                { id: 'goodnight_everyone', vi: 'Chúc mọi người ngủ ngon', en: 'Goodnight everyone', dvi: 'Vẫy chào rồi đi ngủ.', den: 'Waves, then goes to sleep.' },
                { id: 'reminder_bell', vi: 'Chuông nhắc', en: 'Reminder bell', dvi: 'Rung chuông nhắc.', den: 'Rings the reminder bell.' },
                { id: 'wild_west', vi: 'Miền Tây', en: 'Wild West', dvi: 'Huýt sáo điệu miền Tây, nhảy, và hiện cao bồi trên sa mạc.', den: 'Whistles a cowboy tune, dances, and shows cowboys on a desert sunset.' },
                { id: 'formula_one', vi: 'Công thức 1', en: 'Formula One', dvi: 'Chạy tiếng xe F1, mắt đua, và vạch tốc độ phía sau mắt.', den: 'Plays the F1 recording, race eyes, and speed streaks behind the eyes.' },
                { id: 'how_bad', vi: 'Xấu thế nào', en: 'How bad are you', dvi: 'Hiện mắt quỷ đỏ có sừng nhỏ và phát tiếng đi kèm.', den: 'Shows red devil eyes with little horns and plays the matching sound.' },
                { id: 'self_destruct', vi: 'Tự hủy', en: 'Self-destruct', dvi: 'Đếm ngược giả, tắt màn như TV cũ, rồi nói đùa.', den: 'Joke countdown, old-TV power off, then says he was kidding.' }
            ]
        },
        {
            id: 'system',
            vi: 'Hệ thống',
            en: 'System',
            items: [
                { id: 'what_time', vi: 'Mấy giờ', en: 'What time', dvi: 'Hiện giờ trên mặt.', den: 'Shows the time on the face.' },
                { id: 'how_old', vi: 'Bao nhiêu tuổi', en: 'How old', dvi: 'Trả lời tuổi của robot.', den: 'Answers how old he is.' },
                { id: 'my_name', vi: 'Tôi tên gì', en: 'What is my name', dvi: 'Nói tên người robot nhận ra.', den: 'Says the name of the recognized person.' },
                { id: 'check_timer', vi: 'Xem hẹn giờ', en: 'Check timer', dvi: 'Báo thời gian còn lại của hẹn giờ.', den: 'Says how much timer time is left.' },
                { id: 'timer_1m', vi: 'Hẹn giờ 1 phút', en: 'Timer 1 minute', dvi: 'Đặt hẹn giờ 1 phút rồi báo khi hết.', den: 'Sets a 1 minute timer and rings when it ends.' },
                { id: 'timer_5m', vi: 'Hẹn giờ 5 phút', en: 'Timer 5 minutes', dvi: 'Đặt hẹn giờ 5 phút rồi báo khi hết.', den: 'Sets a 5 minute timer and rings when it ends.' },
                { id: 'take_photo', vi: 'Chụp ảnh', en: 'Take a photo', dvi: 'Đếm rồi chụp một tấm.', den: 'Counts down and takes a photo.' },
                { id: 'volume_up', vi: 'To hơn', en: 'Volume up', dvi: 'Tăng âm lượng một nấc.', den: 'Raises the volume one step.' },
                { id: 'volume_down', vi: 'Nhỏ hơn', en: 'Volume down', dvi: 'Giảm âm lượng một nấc.', den: 'Lowers the volume one step.' },
                { id: 'shut_up', vi: 'Im đi', en: 'Be quiet', dvi: 'Bảo robot im lặng.', den: 'Tells him to be quiet.' },
                { id: 'quiet', vi: 'Im lặng', en: 'Quiet', dvi: 'Lệnh im lặng.', den: 'Quiet command.' }
            ]
        },
        {
            id: 'eyes',
            vi: 'Màu mắt',
            en: 'Eye color',
            items: [
                { id: 'eye_teal', vi: 'Mắt teal', en: 'Teal eyes', dvi: 'Đổi mắt sang teal.', den: 'Sets the eyes to teal.' },
                { id: 'eye_orange', vi: 'Mắt cam', en: 'Orange eyes', dvi: 'Đổi mắt sang cam.', den: 'Sets the eyes to orange.' },
                { id: 'eye_yellow', vi: 'Mắt vàng', en: 'Yellow eyes', dvi: 'Đổi mắt sang vàng.', den: 'Sets the eyes to yellow.' },
                { id: 'eye_green', vi: 'Mắt xanh lá', en: 'Green eyes', dvi: 'Đổi mắt sang xanh lá.', den: 'Sets the eyes to green.' },
                { id: 'eye_blue', vi: 'Mắt xanh dương', en: 'Blue eyes', dvi: 'Đổi mắt sang xanh dương.', den: 'Sets the eyes to blue.' },
                { id: 'eye_purple', vi: 'Mắt tím', en: 'Purple eyes', dvi: 'Đổi mắt sang tím.', den: 'Sets the eyes to purple.' },
                { id: 'eye_rainbow', vi: 'Mắt cầu vồng', en: 'Rainbow eyes', dvi: 'Đổi mắt sang cầu vồng.', den: 'Sets the eyes to rainbow.' },
                { id: 'eye_next', vi: 'Màu mắt tiếp', en: 'Next eye color', dvi: 'Đổi sang màu mắt kế tiếp.', den: 'Cycles to the next eye color.' }
            ]
        }
    ];

    var busy = false;

    function lang() {
        if (window.I18N && typeof window.I18N.getLang === 'function') {
            return window.I18N.getLang();
        }
        return 'vi';
    }

    function text(vi, en) {
        return lang() === 'vi' ? vi : en;
    }

    function fold(s) {
        return String(s || '').toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '').replace(/đ/g, 'd');
    }

    function statusEl() {
        return document.getElementById('quickActionStatus');
    }

    function setStatus(msg, kind) {
        var el = statusEl();
        if (!el) return;
        el.textContent = msg;
        el.className = 'quick-status' + (kind ? ' ' + kind : '');
    }

    function render() {
        var root = document.getElementById('quickActionList');
        if (!root) return;
        var q = ((document.getElementById('quickActionFilter') || {}).value || '').trim().toLowerCase();
        root.innerHTML = '';
        GROUPS.forEach(function (group) {
            var items = group.items.filter(function (item) {
                if (!q) return true;
                var blob = fold([item.id, item.vi, item.en, item.dvi, item.den].join(' '));
                return blob.indexOf(fold(q)) !== -1;
            });
            if (!items.length) return;
            var section = document.createElement('section');
            section.className = 'quick-group';
            var h = document.createElement('h3');
            h.textContent = text(group.vi, group.en);
            section.appendChild(h);
            var grid = document.createElement('div');
            grid.className = 'quick-grid';
            items.forEach(function (item) {
                var btn = document.createElement('button');
                btn.type = 'button';
                btn.className = 'quick-btn';
                btn.dataset.id = item.id;
                var title = document.createElement('strong');
                title.textContent = text(item.vi, item.en);
                var desc = document.createElement('span');
                desc.textContent = text(item.dvi, item.den);
                btn.appendChild(title);
                btn.appendChild(desc);
                btn.addEventListener('click', function () { runAction(item); });
                grid.appendChild(btn);
            });
            section.appendChild(grid);
            root.appendChild(section);
        });
    }

    function runAction(item) {
        if (busy) return;
        busy = true;
        setStatus(text('Đang gửi: ', 'Sending: ') + text(item.vi, item.en), '');
        fetch('/api/mods/QuickAction/run?id=' + encodeURIComponent(item.id), { method: 'POST', cache: 'no-store' })
            .then(function (res) { return res.json().then(function (body) { return { ok: res.ok, body: body }; }); })
            .then(function (out) {
                if (!out.ok || !out.body || out.body.ok === false || out.body.status === 'error') {
                    var err = (out.body && (out.body.error || out.body.message)) || text('Không chạy được.', 'Could not run.');
                    setStatus(err, 'bad');
                    return;
                }
                setStatus(text('Đã gửi: ', 'Sent: ') + text(item.vi, item.en) + '. ' + text(item.dvi, item.den), 'ok');
            })
            .catch(function () {
                setStatus(text('Không kết nối được robot.', 'Could not reach the robot.'), 'bad');
            })
            .then(function () { busy = false; });
    }

    function init() {
        var filter = document.getElementById('quickActionFilter');
        if (filter) filter.addEventListener('input', render);
        render();
        document.addEventListener('wireos-i18n', render);
    }

    if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', init);
    } else {
        init();
    }
})();
