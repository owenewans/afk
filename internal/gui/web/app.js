"use strict";
// The afk graphical client. It shows what afkd reports and sends what the user
// does; the same file runs in the native window and in a browser.

const $ = (id) => document.getElementById(id);
function el(tag, cls, text) {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text !== undefined) e.textContent = text;
  return e;
}

// Icons are bb's (asset/bb-license) and Hugeicons (asset/hugeicons-license);
// provider logos are LobeHub's (asset/lobe-icons-license).
const icons = {
  plus: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M12 4.5V19.5M19.5 12H4.5\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"/></svg>",
  file: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M14 2.5H7C5.9 2.5 5 3.4 5 4.5V19.5C5 20.6 5.9 21.5 7 21.5H17C18.1 21.5 19 20.6 19 19.5V7.5L14 2.5ZM14 2.5V7.5H19\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"/></svg>",
  x: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M18 6L6 18M6 6L18 18\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"2\"/></svg>",
  code: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M17 8L18.8398 9.85008C19.6133 10.6279 20 11.0168 20 11.5C20 11.9832 19.6133 12.3721 18.8398 13.1499L17 15\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"/><path d=\"M7 8L5.16019 9.85008C4.38673 10.6279 4 11.0168 4 11.5C4 11.9832 4.38673 12.3721 5.16019 13.1499L7 15\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"/><path d=\"M14.5 4L9.5 20\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"/></svg>",
  bug: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M3.01309 4.99084C2.89323 6.05084 3.55249 8.42285 6.48923 8.42285\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-width=\"1.5\"/><path d=\"M17.5951 8.38081C18.8357 8.57881 21.1132 7.49881 20.9957 5.00281\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-width=\"1.5\"/><path d=\"M20.9928 20.9989C21.0528 19.9429 20.1777 17.5549 17.599 17.4229\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-width=\"1.5\"/><path d=\"M6.45163 17.4708C5.65013 17.2308 3.01306 18.3348 3.01306 20.9988\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-width=\"1.5\"/><path d=\"M9.3299 6.11884C9.35388 5.09884 9.84533 2.99884 12.0029 2.99884C13.9208 2.99884 14.5861 4.61884 14.676 6.11884M6.26131 9.41884C6.38118 8.63884 7.29216 6.81484 9.36586 6.63484C11.4635 6.55564 14.3403 6.58684 14.8797 6.67084C15.5869 6.73377 17.2951 7.43884 17.7506 9.41884C17.9124 10.4388 17.8285 11.8788 17.8524 12.7188C17.8165 13.5588 17.9207 15.2623 17.7565 16.1388C17.6367 17.0988 16.9894 18.4668 16.1024 19.3068C14.7838 20.7228 11.1639 22.2108 8.03534 19.4508C6.41713 17.8908 6.30925 16.3788 6.18939 15.7788C6.15725 15.4571 6.15875 13.8763 6.16541 12.3588C6.14144 11.046 6.17235 9.78063 6.26131 9.41884Z\" stroke=\"currentColor\" stroke-width=\"1.5\"/><path d=\"M3.01306 12.8988H5.9498\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-width=\"1.5\"/><path d=\"M20.9929 12.8988L18.1161 12.8988\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-width=\"1.5\"/><path d=\"M12.0033 16.4988L12.0033 20.2788\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-width=\"1.5\"/></svg>",
  db: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><ellipse cx=\"12\" cy=\"5\" rx=\"8\" ry=\"3\" stroke=\"currentColor\" stroke-width=\"1.5\"/><path d=\"M7 10.842C7.60158 11.0229 8.27434 11.1718 9 11.282\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-width=\"1.5\"/><path d=\"M20 12C20 13.6569 16.4183 15 12 15C7.58172 15 4 13.6569 4 12\" stroke=\"currentColor\" stroke-width=\"1.5\"/><path d=\"M7 17.842C7.60158 18.0229 8.27434 18.1718 9 18.282\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-width=\"1.5\"/><path d=\"M20 5V19C20 20.6569 16.4183 22 12 22C7.58172 22 4 20.6569 4 19V5\" stroke=\"currentColor\" stroke-width=\"1.5\"/></svg>",
  terminal2: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M7 7L8.22654 8.05719C8.74218 8.50163 9 8.72386 9 9C9 9.27614 8.74218 9.49836 8.22654 9.94281L7 11\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"/><path d=\"M11 11H14\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"/><path d=\"M12 21C15.7497 21 17.6246 21 18.9389 20.0451C19.3634 19.7367 19.7367 19.3634 20.0451 18.9389C21 17.6246 21 15.7497 21 12C21 8.25027 21 6.3754 20.0451 5.06107C19.7367 4.6366 19.3634 4.26331 18.9389 3.95491C17.6246 3 15.7497 3 12 3C8.25027 3 6.3754 3 5.06107 3.95491C4.6366 4.26331 4.26331 4.6366 3.95491 5.06107C3 6.3754 3 8.25027 3 12C3 15.7497 3 17.6246 3.95491 18.9389C4.26331 19.3634 4.6366 19.7367 5.06107 20.0451C6.3754 21 8.25027 21 12 21Z\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"/></svg>",
  bolt: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M8.62814 12.6736H8.16918C6.68545 12.6736 5.94358 12.6736 5.62736 12.1844C5.31114 11.6953 5.61244 11.0138 6.21504 9.65083L8.02668 5.55323C8.57457 4.314 8.84852 3.69438 9.37997 3.34719C9.91142 3 10.5859 3 11.935 3H14.0244C15.6632 3 16.4826 3 16.7916 3.53535C17.1007 4.0707 16.6942 4.78588 15.8811 6.21623L14.8092 8.10188C14.405 8.81295 14.2029 9.16849 14.2057 9.45952C14.2094 9.83775 14.4105 10.1862 14.7354 10.377C14.9854 10.5239 15.3927 10.5239 16.2074 10.5239C17.2373 10.5239 17.7523 10.5239 18.0205 10.7022C18.3689 10.9338 18.5513 11.3482 18.4874 11.7632C18.4382 12.0826 18.0918 12.4656 17.399 13.2317L11.8639 19.3523C10.7767 20.5545 10.2331 21.1556 9.86807 20.9654C9.50303 20.7751 9.67833 19.9822 10.0289 18.3962L10.7157 15.2896C10.9826 14.082 11.1161 13.4782 10.7951 13.0759C10.4741 12.6736 9.85877 12.6736 8.62814 12.6736Z\" stroke=\"currentColor\" stroke-linejoin=\"round\" stroke-width=\"1.5\"/></svg>",
  flask: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M14.5405 2V4.48622C14.5405 6.23417 14.5405 7.10814 14.7545 7.94715C14.9685 8.78616 15.3879 9.55654 16.2267 11.0973L17.3633 13.1852C19.5008 17.1115 20.5696 19.0747 19.6928 20.53L19.6792 20.5522C18.7896 22 16.5264 22 12 22C7.47357 22 5.21036 22 4.3208 20.5522L4.30725 20.53C3.43045 19.0747 4.49918 17.1115 6.63666 13.1852L7.7733 11.0973C8.61209 9.55654 9.03149 8.78616 9.24548 7.94715C9.45947 7.10814 9.45947 6.23417 9.45947 4.48622V2\" stroke=\"currentColor\" stroke-width=\"1.5\"/><path d=\"M9 16.002L9.00868 15.9996\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"2\"/><path d=\"M15 18.002L15.0087 17.9996\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"2\"/><path d=\"M8 2L16 2\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"/><path d=\"M7.5 11.5563C8.5 10.4029 10.0994 11.2343 12 12.3182C14.5 13.7439 16 12.65 16.5 11.6152\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-width=\"1.5\"/></svg>",
  cog: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M21.3175 7.14139L20.8239 6.28479C20.4506 5.63696 20.264 5.31305 19.9464 5.18388C19.6288 5.05472 19.2696 5.15664 18.5513 5.36048L17.3311 5.70418C16.8725 5.80994 16.3913 5.74994 15.9726 5.53479L15.6357 5.34042C15.2766 5.11043 15.0004 4.77133 14.8475 4.37274L14.5136 3.37536C14.294 2.71534 14.1842 2.38533 13.9228 2.19657C13.6615 2.00781 13.3143 2.00781 12.6199 2.00781H11.5051C10.8108 2.00781 10.4636 2.00781 10.2022 2.19657C9.94085 2.38533 9.83106 2.71534 9.61149 3.37536L9.27753 4.37274C9.12465 4.77133 8.84845 5.11043 8.48937 5.34042L8.15249 5.53479C7.73374 5.74994 7.25259 5.80994 6.79398 5.70418L5.57375 5.36048C4.85541 5.15664 4.49625 5.05472 4.17867 5.18388C3.86109 5.31305 3.67445 5.63696 3.30115 6.28479L2.80757 7.14139C2.45766 7.74864 2.2827 8.05227 2.31666 8.37549C2.35061 8.69871 2.58483 8.95918 3.05326 9.48012L4.0843 10.6328C4.3363 10.9518 4.51521 11.5078 4.51521 12.0077C4.51521 12.5078 4.33636 13.0636 4.08433 13.3827L3.05326 14.5354C2.58483 15.0564 2.35062 15.3168 2.31666 15.6401C2.2827 15.9633 2.45766 16.2669 2.80757 16.8741L3.30114 17.7307C3.67443 18.3785 3.86109 18.7025 4.17867 18.8316C4.49625 18.9608 4.85542 18.8589 5.57377 18.655L6.79394 18.3113C7.25263 18.2055 7.73387 18.2656 8.15267 18.4808L8.4895 18.6752C8.84851 18.9052 9.12464 19.2442 9.2775 19.6428L9.61149 20.6403C9.83106 21.3003 9.94085 21.6303 10.2022 21.8191C10.4636 22.0078 10.8108 22.0078 11.5051 22.0078H12.6199C13.3143 22.0078 13.6615 22.0078 13.9228 21.8191C14.1842 21.6303 14.294 21.3003 14.5136 20.6403L14.8476 19.6428C15.0004 19.2442 15.2765 18.9052 15.6356 18.6752L15.9724 18.4808C16.3912 18.2656 16.8724 18.2055 17.3311 18.3113L18.5513 18.655C19.2696 18.8589 19.6288 18.9608 19.9464 18.8316C20.264 18.7025 20.4506 18.3785 20.8239 17.7307L21.3175 16.8741C21.6674 16.2669 21.8423 15.9633 21.8084 15.6401C21.7744 15.3168 21.5402 15.0564 21.0718 14.5354L20.0407 13.3827C19.7887 13.0636 19.6098 12.5078 19.6098 12.0077C19.6098 11.5078 19.7888 10.9518 20.0407 10.6328L21.0718 9.48012C21.5402 8.95918 21.7744 8.69871 21.8084 8.37549C21.8423 8.05227 21.6674 7.74864 21.3175 7.14139Z\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-width=\"1.5\"/><path d=\"M15.5195 12C15.5195 13.933 13.9525 15.5 12.0195 15.5C10.0865 15.5 8.51953 13.933 8.51953 12C8.51953 10.067 10.0865 8.5 12.0195 8.5C13.9525 8.5 15.5195 10.067 15.5195 12Z\" stroke=\"currentColor\" stroke-width=\"1.5\"/></svg>",
  globe: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><circle cx=\"12\" cy=\"12\" r=\"10\" stroke=\"currentColor\" stroke-width=\"1.5\"/><path d=\"M8 12C8 18 12 22 12 22C12 22 16 18 16 12C16 6 12 2 12 2C12 2 8 6 8 12Z\" stroke=\"currentColor\" stroke-linejoin=\"round\" stroke-width=\"1.5\"/><path d=\"M21 15H3\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"/><path d=\"M21 9H3\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"/></svg>",
  lock: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M12 16.5V14.5\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-width=\"1.5\"/><path d=\"M4.2678 18.8447C4.49268 20.515 5.87612 21.8235 7.55965 21.9009C8.97626 21.966 10.4153 22 12 22C13.5847 22 15.0237 21.966 16.4403 21.9009C18.1239 21.8235 19.5073 20.515 19.7322 18.8447C19.8789 17.7547 20 16.6376 20 15.5C20 14.3624 19.8789 13.2453 19.7322 12.1553C19.5073 10.485 18.1239 9.17649 16.4403 9.09909C15.0237 9.03397 13.5847 9 12 9C10.4153 9 8.97626 9.03397 7.55965 9.09909C5.87612 9.17649 4.49268 10.485 4.2678 12.1553C4.12104 13.2453 3.99999 14.3624 3.99999 15.5C3.99999 16.6376 4.12104 17.7547 4.2678 18.8447Z\" stroke=\"currentColor\" stroke-width=\"1.5\"/><path d=\"M7.5 9V6.5C7.5 4.01472 9.51472 2 12 2C14.4853 2 16.5 4.01472 16.5 6.5V9\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"/></svg>",
  send2: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M21.0477 3.05293C18.8697 0.707363 2.48648 6.4532 2.50001 8.551C2.51535 10.9299 8.89809 11.6617 10.6672 12.1581C11.7311 12.4565 12.016 12.7625 12.2613 13.8781C13.3723 18.9305 13.9301 21.4435 15.2014 21.4996C17.2278 21.5892 23.1733 5.342 21.0477 3.05293Z\" stroke=\"currentColor\" stroke-width=\"1.5\"/><path d=\"M11.5 12.5L15 9\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"/></svg>",
  chat: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M12.0045 12H12.0135M16 12H16.009M8.009 12H8.01797\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"2\"/><path d=\"M21.5 12C21.5 17.2467 17.2467 21.5 12 21.5C10.3719 21.5 8.8394 21.0904 7.5 20.3687C5.63177 19.362 4.37462 20.2979 3.26592 20.4658C3.09774 20.4913 2.93024 20.4302 2.80997 20.31C2.62741 20.1274 2.59266 19.8451 2.6935 19.6074C3.12865 18.5818 3.5282 16.6382 2.98341 15C2.6698 14.057 2.5 13.0483 2.5 12C2.5 6.75329 6.75329 2.5 12 2.5C17.2467 2.5 21.5 6.75329 21.5 12Z\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"/></svg>",
  phone: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M12 19H12.01\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"2\"/><path d=\"M13.5 2H10.5C8.14298 2 6.96447 2 6.23223 2.73223C5.5 3.46447 5.5 4.64298 5.5 7V17C5.5 19.357 5.5 20.5355 6.23223 21.2678C6.96447 22 8.14298 22 10.5 22H13.5C15.857 22 17.0355 22 17.7678 21.2678C18.5 20.5355 18.5 19.357 18.5 17V7C18.5 4.64298 18.5 3.46447 17.7678 2.73223C17.0355 2 15.857 2 13.5 2Z\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"/></svg>",
  edit: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M16.4249 4.60509L17.4149 3.6151C18.2351 2.79497 19.5648 2.79497 20.3849 3.6151C21.205 4.43524 21.205 5.76493 20.3849 6.58507L19.3949 7.57506M16.4249 4.60509L9.76558 11.2644C9.25807 11.772 8.89804 12.4078 8.72397 13.1041L8 16L10.8959 15.276C11.5922 15.102 12.228 14.7419 12.7356 14.2344L19.3949 7.57506M16.4249 4.60509L19.3949 7.57506\" stroke=\"currentColor\" stroke-linejoin=\"round\" stroke-width=\"1.5\"/><path d=\"M18.9999 13.5C18.9999 16.7875 18.9999 18.4312 18.092 19.5376C17.9258 19.7401 17.7401 19.9258 17.5375 20.092C16.4312 21 14.7874 21 11.4999 21H11C7.22876 21 5.34316 21 4.17159 19.8284C3.00003 18.6569 3 16.7712 3 13V12.5C3 9.21252 3 7.56879 3.90794 6.46244C4.07417 6.2599 4.2599 6.07417 4.46244 5.90794C5.56879 5 7.21252 5 10.5 5\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"/></svg>",
  key: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M15.5 14.5C18.8137 14.5 21.5 11.8137 21.5 8.5C21.5 5.18629 18.8137 2.5 15.5 2.5C12.1863 2.5 9.5 5.18629 9.5 8.5C9.5 9.38041 9.68962 10.2165 10.0303 10.9697L2.5 18.5V21.5H5.5V19.5H7.5V17.5H9.5L13.0303 13.9697C13.7835 14.3104 14.6196 14.5 15.5 14.5Z\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"/><path d=\"M17.5 6.5L16.5 7.5\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"/></svg>",
  toggle: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M2 12C2 8.31087 2 6.4663 2.81382 5.15877C3.1149 4.67502 3.48891 4.25427 3.91891 3.91554C5.08116 3 6.72077 3 10 3H14C17.2792 3 18.9188 3 20.0811 3.91554C20.5111 4.25427 20.8851 4.67502 21.1862 5.15877C22 6.4663 22 8.31087 22 12C22 15.6891 22 17.5337 21.1862 18.8412C20.8851 19.325 20.5111 19.7457 20.0811 20.0845C18.9188 21 17.2792 21 14 21H10C6.72077 21 5.08116 21 3.91891 20.0845C3.48891 19.7457 3.1149 19.325 2.81382 18.8412C2 17.5337 2 15.6891 2 12Z\" stroke=\"currentColor\" stroke-width=\"1.5\"></path><path d=\"M9.5 3L9.5 21\" stroke=\"currentColor\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M5 7H6M5 10H6\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  home: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M12.8924 2.80982L21.4876 9.59547C21.8112 9.85095 22 10.2405 22 10.6528C22 11.3969 21.3969 12 20.6528 12H20V15.5C20 18.3284 20 19.7426 19.1213 20.6213C18.2426 21.5 16.8284 21.5 14 21.5H10C7.17157 21.5 5.75736 21.5 4.87868 20.6213C4 19.7426 4 18.3284 4 15.5V12H3.34716C2.60315 12 2 11.3969 2 10.6528C2 10.2405 2.1888 9.85095 2.5124 9.59547L11.1076 2.80982C11.3617 2.60915 11.6761 2.5 12 2.5C12.3239 2.5 12.6383 2.60915 12.8924 2.80982Z\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M14.5 21.5V17C14.5 16.0654 14.5 15.5981 14.299 15.25C14.1674 15.022 13.978 14.8326 13.75 14.701C13.4019 14.5 12.9346 14.5 12 14.5C11.0654 14.5 10.5981 14.5 10.25 14.701C10.022 14.8326 9.83261 15.022 9.70096 15.25C9.5 15.5981 9.5 16.0654 9.5 17V21.5\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  search: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M17 17L21 21\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M19 11C19 6.58172 15.4183 3 11 3C6.58172 3 3 6.58172 3 11C3 15.4183 6.58172 19 11 19C15.4183 19 19 15.4183 19 11Z\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  settings: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M3.95631 10.5829L3.03254 9.07084C2.74505 8.60024 2.7389 8.00978 3.01652 7.5333L3.63533 6.47124C3.90953 6.00064 4.41721 5.71571 4.96162 5.7269L6.69131 5.76245C6.92616 5.76728 7.15379 5.68727 7.34333 5.54846C7.79531 5.21745 8.28334 4.93276 8.80042 4.70139C9.01191 4.60675 9.19222 4.45165 9.30469 4.24903L10.1203 2.77965C10.3847 2.30328 10.8865 2.00781 11.4312 2.00781H12.6937C13.2384 2.00781 13.7403 2.30329 14.0047 2.77966L14.8202 4.24902C14.9327 4.45165 15.113 4.60675 15.3245 4.70139C15.8416 4.93274 16.3296 5.2174 16.7815 5.54838C16.9711 5.68718 17.1987 5.76718 17.4336 5.76235L19.1634 5.72676C19.7078 5.71557 20.2155 6.00049 20.4897 6.47111L21.1085 7.53314C21.3862 8.00963 21.38 8.60009 21.0925 9.07068L20.1687 10.5828C20.0481 10.7803 20.002 11.0134 20.0235 11.2439C20.0707 11.7486 20.0707 12.267 20.0235 12.7717C20.002 13.0022 20.0481 13.2353 20.1687 13.4329L21.0924 14.9448C21.3799 15.4154 21.3861 16.0058 21.1084 16.4823L20.4896 17.5444C20.2154 18.015 19.7077 18.2999 19.1633 18.2887L17.4338 18.2531C17.1989 18.2483 16.9713 18.3283 16.7817 18.4671C16.3297 18.7982 15.8416 19.0829 15.3245 19.3142C15.113 19.4089 14.9327 19.564 14.8202 19.7666L14.0047 21.236C13.7403 21.7123 13.2384 22.0078 12.6937 22.0078H11.4312C10.8866 22.0078 10.3847 21.7123 10.1203 21.236L9.30468 19.7665C9.19222 19.5639 9.01191 19.4088 8.80042 19.3142C8.28329 19.0828 7.79519 18.798 7.34316 18.467C7.15362 18.3282 6.92597 18.2482 6.69111 18.253L4.96175 18.2886C4.41733 18.2998 3.90963 18.0148 3.63543 17.5442L3.01663 16.4822C2.739 16.0057 2.74515 15.4152 3.03264 14.9446L3.95631 13.4327C4.07699 13.2351 4.12309 13.002 4.10154 12.7715C4.05437 12.267 4.05438 11.7486 4.10154 11.244C4.12308 11.0135 4.07699 10.7805 3.95631 10.5829Z\" stroke=\"currentColor\" stroke-width=\"1.5\"></path><circle cx=\"12.0625\" cy=\"12.0078\" r=\"3.5\" stroke=\"currentColor\" stroke-width=\"1.5\"></circle></svg>",
  usage: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M8 9V17\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M13 5V17\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M18 13V17\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M3 3V13C3 16.7712 3 18.6569 4.17157 19.8284C5.34315 21 7.22876 21 11 21H21\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  new: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M12 21.5C17.2467 21.5 21.5 17.2467 21.5 12C21.5 6.75329 17.2467 2.5 12 2.5C6.75329 2.5 2.5 6.75329 2.5 12C2.5 13.3377 2.66372 14.5604 3.1189 15.6954C3.81756 17.4374 3.68195 18.9241 2.5 20.5C3.86146 21.1644 5.86811 21.1419 7 20.0725C8.45323 20.9748 10.1636 21.5 12 21.5Z\" stroke=\"currentColor\" stroke-linecap=\"square\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M15.5 12H8.5M12 8.5V15.5\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  dots: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M6.00449 12.5V12M18.0045 12.5V12M12.0045 12.5V12M7.00449 12.5C7.00449 11.9477 6.55677 11.5 6.00449 11.5C5.4522 11.5 5.00449 11.9477 5.00449 12.5C5.00449 13.0523 5.4522 13.5 6.00449 13.5C6.55677 13.5 7.00449 13.0523 7.00449 12.5ZM19.0045 12.5C19.0045 11.9477 18.5568 11.5 18.0045 11.5C17.4522 11.5 17.0045 11.9477 17.0045 12.5C17.0045 13.0523 17.4522 13.5 18.0045 13.5C18.5568 13.5 19.0045 13.0523 19.0045 12.5ZM13.0045 12.5C13.0045 11.9477 12.5568 11.5 12.0045 11.5C11.4522 11.5 11.0045 11.9477 11.0045 12.5C11.0045 13.0523 11.4522 13.5 12.0045 13.5C12.5568 13.5 13.0045 13.0523 13.0045 12.5Z\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  spinner: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M7.5 7.5L8.72654 8.55719C9.24218 9.00163 9.5 9.22386 9.5 9.5C9.5 9.77614 9.24218 9.99836 8.72654 10.4428L7.5 11.5\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M11.5 12.5H15.5\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M12 21C15.7497 21 17.6246 21 18.9389 20.0451C19.3634 19.7367 19.7367 19.3634 20.0451 18.9389C21 17.6246 21 15.7497 21 12C21 8.25027 21 6.3754 20.0451 5.06107C19.7367 4.6366 19.3634 4.26331 18.9389 3.95491C17.6246 3 15.7497 3 12 3C8.25027 3 6.3754 3 5.06107 3.95491C4.6366 4.26331 4.26331 4.6366 3.95491 5.06107C3 6.3754 3 8.25027 3 12C3 15.7497 3 17.6246 3.95491 18.9389C4.26331 19.3634 4.6366 19.7367 5.06107 20.0451C6.3754 21 8.25027 21 12 21Z\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  chevdown: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M18 9.00005C18 9.00005 13.5811 15 12 15C10.4188 15 6 9 6 9\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  send: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M20 3V5.07692C20 7.07786 20 8.07833 19.8547 8.91545C19.0547 13.5235 15.0934 17.1376 10.0426 17.8674C9.12509 18 7.19318 18 5 18\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M7 21C6.39316 20.4102 4 18.8403 4 18C4 17.1597 6.39316 15.5898 7 15\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  copy: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M7.5 14.5C7.5 11.2002 7.5 9.55025 8.52513 8.52513C9.55025 7.5 11.2002 7.5 14.5 7.5C17.7998 7.5 19.4497 7.5 20.4749 8.52513C21.5 9.55025 21.5 11.2002 21.5 14.5C21.5 17.7998 21.5 19.4497 20.4749 20.4749C19.4497 21.5 17.7998 21.5 14.5 21.5C11.2002 21.5 9.55025 21.5 8.52513 20.4749C7.5 19.4497 7.5 17.7998 7.5 14.5Z\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M7.5 16.5C6.10355 16.5 5.40533 16.5 4.84402 16.3036C3.83866 15.9518 3.0482 15.1613 2.69641 14.156C2.5 13.5947 2.5 12.8964 2.5 11.5V9.5C2.5 6.20017 2.5 4.55025 3.52513 3.52513C4.55025 2.5 6.20017 2.5 9.5 2.5H11.5C12.8964 2.5 13.5947 2.5 14.156 2.69641C15.1613 3.0482 15.9518 3.83866 16.3036 4.84402C16.5 5.40533 16.5 6.10355 16.5 7.5\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  terminal: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M7.5 7.5L8.72654 8.55719C9.24218 9.00163 9.5 9.22386 9.5 9.5C9.5 9.77614 9.24218 9.99836 8.72654 10.4428L7.5 11.5\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M11.5 12.5H15.5\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M12 21C15.7497 21 17.6246 21 18.9389 20.0451C19.3634 19.7367 19.7367 19.3634 20.0451 18.9389C21 17.6246 21 15.7497 21 12C21 8.25027 21 6.3754 20.0451 5.06107C19.7367 4.6366 19.3634 4.26331 18.9389 3.95491C17.6246 3 15.7497 3 12 3C8.25027 3 6.3754 3 5.06107 3.95491C4.6366 4.26331 4.26331 4.6366 3.95491 5.06107C3 6.3754 3 8.25027 3 12C3 15.7497 3 17.6246 3.95491 18.9389C4.26331 19.3634 4.6366 19.7367 5.06107 20.0451C6.3754 21 8.25027 21 12 21Z\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  chevright: "<svg viewBox=\"0 0 16 16\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" stroke-linejoin=\"round\"><path d=\"M6 4l4 4-4 4\"></path></svg>",
  magnify: "<svg viewBox=\"0 0 24 24\" fill=\"none\"><path d=\"M17 17L21 21\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path><path d=\"M19 11C19 6.58172 15.4183 3 11 3C6.58172 3 3 6.58172 3 11C3 15.4183 6.58172 19 11 19C15.4183 19 19 15.4183 19 11Z\" stroke=\"currentColor\" stroke-linecap=\"round\" stroke-linejoin=\"round\" stroke-width=\"1.5\"></path></svg>",
  check: "<svg viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" stroke-linejoin=\"round\"><path d=\"m5 13 4.5 4.5L19 7\"/></svg>",
  stop: "<svg viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" stroke-linejoin=\"round\"><rect x=\"6.5\" y=\"6.5\" width=\"11\" height=\"11\" rx=\"2\" fill=\"currentColor\"/></svg>",
  refresh: "<svg viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" stroke-linejoin=\"round\"><path d=\"M20 12a8 8 0 1 1-2.3-5.6L20 8.5\"/><path d=\"M20 3.5v5h-5\"/></svg>",
  brain: "<svg viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" stroke-linejoin=\"round\"><path d=\"M12 5a3 3 0 0 0-6 .5A3.5 3.5 0 0 0 4 12a3.5 3.5 0 0 0 3 5.5A2.6 2.6 0 0 0 12 19zM12 5a3 3 0 0 1 6 .5 3.5 3.5 0 0 1 2 6.5 3.5 3.5 0 0 1-3 5.5A2.6 2.6 0 0 1 12 19z\"/></svg>",
  key: "<svg viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" stroke-linejoin=\"round\"><circle cx=\"8\" cy=\"15\" r=\"4.5\"/><path d=\"m11.5 11.5 8-8M16 7l3 3\"/></svg>",
  compact: "<svg viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" stroke-linejoin=\"round\"><path d=\"M5 4h14M5 20h14M12 7v4M12 17v-4M9 9l3 3 3-3M9 15l3-3 3 3\"/></svg>",
  run: "<svg viewBox=\"0 0 24 24\" fill=\"none\" stroke=\"currentColor\" stroke-width=\"1.5\" stroke-linecap=\"round\" stroke-linejoin=\"round\"><circle cx=\"12\" cy=\"12\" r=\"8.5\" stroke-dasharray=\"3.2 3.5\"/></svg>",
};
function icon(name, cls) {
  const s = el("span", "icon " + (cls || "icon16"));
  s.innerHTML = icons[name];
  return s;
}
document.querySelectorAll("[data-icon]").forEach((e) => {
  e.insertAdjacentHTML("afterbegin", icons[e.dataset.icon]);
  e.classList.add("has-icon");
});

const logos = {
  anthropic: "claude", antigravity: "antigravity", cerebras: "cerebras", copilot: "githubcopilot", deepseek: "deepseek",
  "fireworks-ai": "fireworks", "github-copilot": "githubcopilot", google: "gemini", "google-vertex": "gemini", groq: "groq",
  mistral: "mistral", moonshotai: "moonshot", nvidia: "nvidia", openai: "openai", "openai-codex": "openai", openrouter: "openrouter",
  togetherai: "together", xai: "grok", zai: "zai",
};

// what the namer in afkd can pick for a session
const sessionIcons = { code: "code", bug: "bug", db: "db", terminal: "terminal2", bolt: "bolt", flask: "flask", cog: "cog", globe: "globe", lock: "lock", send: "send2" };
function logo(provider, cls) {
  const s = el("span", "logo " + cls), l = logos[provider];
  s.setAttribute("aria-hidden", "true");
  if (l) {
    s.style.maskImage = s.style.webkitMaskImage = "url(logo-" + l + ".svg)";
    s.classList.add("mask");
  } else {
    s.textContent = (provider || "?")[0].toUpperCase();
    s.classList.add("letter");
  }
  return s;
}

// ---- connection -------------------------------------------------------------

const native = location.protocol === "wails:" || location.hostname === "wails.localhost";

const rpc = {
  next: 1,
  waiting: new Map(),
  send: null,
  close: null,
  call(method, params) {
    if (!this.send) return Promise.reject(new Error("connection closed"));
    const id = this.next++;
    return new Promise((ok, fail) => {
      this.waiting.set(id, { ok, fail });
      this.send(JSON.stringify({ id, method, params }));
    });
  },
  receive(line) {
    const m = JSON.parse(line);
    if (m.id && !m.method) {
      const w = this.waiting.get(m.id);
      this.waiting.delete(m.id);
      if (!w) return;
      if (m.error) w.fail(new Error(m.error.message));
      else w.ok(m.result);
      return;
    }
    onNotification(m.method, m.params);
  },
  dropped() {
    this.send = this.close = null;
    for (const w of this.waiting.values()) w.fail(new Error("connection closed"));
    this.waiting.clear();
  },
};

function token() {
  const m = location.hash.match(/token=([0-9a-f]+)/);
  if (m) {
    localStorage.setItem("afk-token", m[1]);
    history.replaceState(null, "", location.pathname);
  }
  return localStorage.getItem("afk-token") || "";
}

let nativeGen = 0;
function open() {
  if (native) {
    return window.go.main.App.Connect().then((gen) => {
      nativeGen = gen;
      rpc.send = (line) => window.go.main.App.Send(line);
    });
  }
  return new Promise((ok, fail) => {
    const scheme = location.protocol === "https:" ? "wss://" : "ws://";
    const ws = new WebSocket(scheme + location.host + "/ws?token=" + encodeURIComponent(token()));
    ws.onopen = () => {
      rpc.send = (line) => ws.send(line);
      rpc.close = () => ws.close();
      ok();
    };
    ws.onmessage = (e) => rpc.receive(e.data);
    ws.onclose = () => {
      fail(new Error("connection closed"));
      if (rpc.close) lost();
    };
  });
}

function lost() {
  rpc.dropped();
  state.running = false;
  $("offline").hidden = false;
}

let connecting = false;
async function connect() {
  if (connecting) return;
  connecting = true;
  const b = $("reconnect");
  b.textContent = "Connecting";
  try {
    await open();
    state.cfg = await rpc.call("config.get");
    applyTheme(state.cfg.Theme);
    state.sessions = (await rpc.call("session.list")) || [];
    loadNames();
    if (state.sid) await attach(state.sid);
    $("offline").hidden = true;
    draw();
    renderSessions();
  } catch (e) {
    $("offline").hidden = false;
  }
  b.textContent = "Reconnect";
  connecting = false;
}

// ---- state ------------------------------------------------------------------

const state = {
  cfg: { Theme: "dark", Model: "", Thinking: "medium" },
  sessions: [],
  sid: "",
  info: null,
  items: [],
  work: -1,
  running: false,
  meter: null,
  meterAt: 0,
  expand: false,
  efforts: {},
  names: {},
  menu: null, // {kind, cmd, items, cur, stage, target, confirm, url, code}
  pal: 0,
};

function outputText(s) {
  return s.split("\n").filter((l) => !l.startsWith("[afk] ")).join("\n").replace(/\s+$/, "");
}
function commandOf(args) {
  if (args && typeof args === "object") return args.command || JSON.stringify(args);
  try {
    return JSON.parse(args).command || args;
  } catch {
    return String(args);
  }
}
const textOf = (m) => (m.parts || []).filter((p) => p.kind === "text").map((p) => p.text || "").join("");

function itemsFromMessages(msgs) {
  const out = [];
  let work = null;
  const newWork = (at) => {
    work = { kind: "work", start: Date.parse(at), secs: 0, kids: [] };
    out.push(work);
  };
  const bump = (at) => {
    if (work && work.start > 0) work.secs = Math.max(0, (Date.parse(at) - work.start) / 1000);
  };
  for (const m of msgs || []) {
    if (m.role === "user") {
      if (textOf(m).startsWith("[afk]")) {
        out.push({ kind: "notice", text: "earlier conversation compacted" });
        work = null;
        continue;
      }
      out.push({ kind: "user", text: textOf(m), files: (m.parts || []).filter((p) => p.kind === "file").map((p) => p.text), at: Date.parse(m.at) });
      newWork(m.at);
    } else if (m.role === "assistant") {
      if (!work) newWork(m.at);
      let text = "";
      const calls = [];
      for (const p of m.parts || []) {
        if (p.kind === "thinking" && !p.redacted && p.text) work.kids.push({ kind: "think", text: p.text });
        else if (p.kind === "text") text += p.text || "";
        else if (p.kind === "tool_call") calls.push({ kind: "bash", id: p.id, text: commandOf(p.args), out: null });
      }
      if (calls.length) {
        if (text.trim()) work.kids.push({ kind: "narr", text });
        work.kids.push(...calls);
      } else if (text.trim()) {
        out.push({ kind: "assistant", text, at: Date.parse(m.at) });
      }
      if (m.stop === "error" && m.err) out.push({ kind: "error", text: m.err });
      bump(m.at);
    } else if (m.role === "tool" && work) {
      for (const k of work.kids) if (k.kind === "bash" && k.id === m.tool_call_id) k.out = outputText(textOf(m));
      bump(m.at);
    }
  }
  return out;
}

function applyEvent(e) {
  const w = state.items[state.work];
  const last = state.items[state.items.length - 1];
  const touch = (it) => { if (it) it.dirty = true; };
  switch (e.type) {
    case "user":
      state.items.push({ kind: "user", text: e.text || "", files: e.files || [], at: Date.now(), fresh: true }, { kind: "work", start: Date.now(), secs: 0, kids: [], fresh: true });
      state.work = state.items.length - 1;
      state.running = true;
      touch(w);
      scrollToEnd();
      break;
    case "thinking": {
      if (!w) break;
      const k = w.kids[w.kids.length - 1];
      if (k && k.kind === "think") k.text += e.text;
      else w.kids.push({ kind: "think", text: e.text });
      touch(w);
      break;
    }
    case "text":
      if (!last || last.kind !== "assistant" || state.items.length - 1 <= state.work) state.items.push({ kind: "assistant", text: "", at: Date.now(), fresh: true });
      state.items[state.items.length - 1].text += e.text;
      touch(state.items[state.items.length - 1]);
      break;
    case "tool":
      if (!w) break;
      if (last && last.kind === "assistant" && state.items.length - 1 > state.work) {
        w.kids.push({ kind: "narr", text: last.text });
        state.items.pop();
      }
      w.kids.push({ kind: "bash", id: e.id, text: commandOf(e.text), out: null });
      touch(w);
      break;
    case "tool_result":
      if (!w) break;
      for (const k of w.kids) if (k.kind === "bash" && k.id === e.id) k.out = outputText(e.text || "");
      touch(w);
      break;
    case "notice":
    case "error":
      state.items.push({ kind: e.type, text: e.text, fresh: true });
      break;
    case "idle":
      state.running = false;
      retryPictures();
      if (w && w.start > 0) w.secs = (Date.now() - w.start) / 1000;
      touch(w);
      break;
    case "resync":
      attach(state.sid);
      return;
  }
  if (e.meter) {
    state.meter = e.meter;
    state.meterAt = Date.now();
  }
  draw();
}

function onNotification(method, p) {
  if (method === "event") {
    if (p.session === want) early.push(p.event);
    else if (p.session === state.sid && !want) applyEvent(p.event);
  } else if (method === "session.changed") {
    const i = state.sessions.findIndex((s) => s.id === p.id);
    if (i < 0) state.sessions.unshift(p);
    else state.sessions[i] = p;
    state.sessions.sort((a, b) => b.updated - a.updated);
    if (p.id === state.sid && state.info) {
      state.info.name = p.name;
      state.info.icon = p.icon;
    }
    renderSessions();
    if (state.menu && state.menu.kind === "sessions") {
      state.menu.items = sessionItems();
      renderPanel();
    }
    draw();
  } else if (method === "auth.oauth.done") {
    const mn = state.menu;
    if (!mn || mn.stage !== "oauth" || mn.target.id !== p.provider) return;
    closeMenu();
    if (p.error) notify("Sign-in to " + mn.target.label + " failed: " + p.error, true);
    else {
      notify("Signed in to " + mn.target.label);
      loadNames();
    }
  }
}

// Clicking through sessions quickly keeps one request in flight and then asks
// for wherever the user ended up; events that beat the reply wait for it.
let want = null, flight = null, early = [];

function attach(id) {
  want = id;
  state.sid = id;
  renderSessions();
  if (!flight) flight = pump().finally(() => { flight = null; });
  return flight;
}

async function pump() {
  while (want) {
    const id = want;
    early = [];
    let res;
    try {
      res = await rpc.call("session.attach", { id });
    } catch (e) {
      if (want !== id) continue;
      want = null;
      state.sid = state.info ? state.info.id : "";
      renderSessions();
      throw e;
    }
    if (want !== id) continue;
    want = null;
    state.info = res.info;
    state.items = itemsFromMessages(res.messages);
    state.work = -1;
    for (let i = state.items.length - 1; i >= 0; i--) {
      if (state.items[i].kind === "work") { state.work = i; break; }
    }
    state.running = res.info.running;
    state.meter = res.info.meter;
    state.meterAt = Date.now();
    for (const e of early.splice(0)) if (e.type !== "resync") applyEvent(e);
    draw();
    chat.classList.remove("enter");
    requestAnimationFrame(() => chat.classList.add("enter"));
    renderSessions();
    scrollToEnd();
  }
}

function newSession() {
  want = null;
  if (state.sid) rpc.call("session.detach").catch(() => {});
  Object.assign(state, { sid: "", info: null, items: [], work: -1, running: false, meter: null });
  draw();
  renderSessions();
  input.focus();
}

function openSession(id) {
  drawer(false);
  if (id === "new") return newSession();
  if (id === state.sid && !want) return;
  attach(id).catch((e) => notify(e.message, true));
}

function modelKey() {
  if (state.info && state.info.provider) return state.info.provider + "/" + state.info.model;
  return state.cfg.Model;
}
const thinkingNow = () => (state.info && state.info.thinking) || state.cfg.Thinking;

let sending = false;
async function submit(text) {
  if (state.running || sending || uploading()) return;
  sending = true;
  const files = attached.splice(0);
  renderFiles();
  input.value = "";
  fit();
  try {
    if (!state.sid) {
      const key = modelKey();
      const cut = key.indexOf("/");
      const info = await rpc.call("session.new", cut > 0 ? { provider: key.slice(0, cut), model: key.slice(cut + 1) } : {});
      await attach(info.id);
      const think = state.cfg.Thinking;
      if (think && think !== info.thinking) {
        await rpc.call("session.thinking", { id: info.id, level: think }).then(() => { state.info.thinking = think; }, () => {});
      }
    }
    await rpc.call("session.send", { id: state.sid, text, files: files.map((f) => f.path) });
    for (const f of files) if (f.url) URL.revokeObjectURL(f.url);
  } catch (e) {
    attached.unshift(...files);
    renderFiles();
    let msg = e.message;
    if (msg.includes("no model chosen")) msg += " (/login, then /model)";
    notify(msg, true);
    input.value = text;
    fit();
  }
  sending = false;
  draw();
}

function interrupt() {
  if (state.running && state.sid) rpc.call("session.interrupt", { id: state.sid }).catch((e) => notify(e.message, true));
}

// ---- chat -------------------------------------------------------------------

const md = window.markdownit({ linkify: true, breaks: true });
const okLink = md.validateLink;
md.validateLink = (url) => /^file:\/\//i.test(url) || okLink(url);
const mdClasses = {
  paragraph_open: "mb-2 last:mb-0",
  bullet_list_open: "mb-2 list-disc pl-5",
  ordered_list_open: "mb-2 list-decimal pl-5",
  list_item_open: "mb-1",
  link_open: "break-words [overflow-wrap:anywhere] underline underline-offset-2",
  blockquote_open: "my-2 border-l-2 pl-3 text-muted-foreground",
  th_open: "border border-border px-2 py-1 text-left font-medium",
  td_open: "border border-border px-2 py-1",
  table_open: "border border-border",
};
md.core.ruler.push("bb", (st) => {
  for (const t of st.tokens) {
    if (mdClasses[t.type]) t.attrJoin("class", mdClasses[t.type]);
    for (const c of t.children || []) if (mdClasses[c.type]) c.attrJoin("class", mdClasses[c.type]);
  }
});
// A picture on this computer is fetched from afkd and shown; one on the web
// stays a link, so reading an answer never calls out to anybody.
md.renderer.rules.image = (t, i, o, env, self) => {
  const src = t[i].attrGet("src") || "", alt = self.renderInlineAsText(t[i].children || [], o, env);
  const esc = md.utils.escapeHtml;
  if (/^https?:/i.test(src)) return '<a href="' + esc(src) + '" class="' + mdClasses.link_open + '">' + esc(alt || src) + "</a>";
  let path = src;
  try { path = decodeURIComponent(src); } catch {}
  return '<span class="pic" data-path="' + esc(path) + '" data-alt="' + esc(alt) + '"></span>';
};

const pictures = new Map(); // session and path -> { url } | { failed } | { wait }
function hydrate(body) {
  for (const box of body.querySelectorAll(".pic")) {
    const sid = state.sid, key = sid + "\n" + box.dataset.path;
    let p = pictures.get(key);
    if (!p) {
      p = {};
      p.wait = rpc.call("session.image", { id: sid, path: box.dataset.path })
        .then((r) => { p.url = "data:" + r.mime + ";base64," + r.data; }, () => { p.failed = true; });
      pictures.set(key, p);
    }
    const show = (fresh) => {
      if (p.failed) {
        box.className = "pic-missing";
        box.textContent = box.dataset.alt || box.dataset.path;
        return;
      }
      const img = el("img", fresh ? "fresh" : "");
      img.alt = box.dataset.alt;
      img.onload = () => {
        box.classList.remove("loading");
        if (stick) scroller.scrollTop = scroller.scrollHeight;
      };
      img.onclick = () => lightbox(img);
      img.src = p.url;
      box.replaceChildren(img);
    };
    if (p.url || p.failed) show(false);
    else {
      box.classList.add("loading");
      p.wait.then(() => show(true));
    }
  }
}
function retryPictures() {
  let again = false;
  for (const [k, p] of pictures) if (p.failed) again = pictures.delete(k) || again;
  if (again) for (const it of state.items) if (it.kind === "assistant" && it.text.includes("![")) it.dirty = true;
}

// the picture grows out of its place in the chat, and goes back into it
let zoomed = null;
function lightbox(from) {
  if (zoomed) return;
  const back = el("div", "lightbox"), img = el("img");
  img.src = from.src;
  img.alt = from.alt;
  back.append(img);
  document.body.append(back);
  const fly = (out) => {
    const a = from.getBoundingClientRect(), b = img.getBoundingClientRect();
    if (!a.width || !b.width || matchMedia("(prefers-reduced-motion: reduce)").matches) return null;
    const at = { transform: `translate(${a.left + a.width / 2 - b.left - b.width / 2}px, ${a.top + a.height / 2 - b.top - b.height / 2}px) scale(${a.width / b.width})` };
    return img.animate(out ? [{}, at] : [at, {}], { duration: 320, easing: "cubic-bezier(.32,.72,0,1)", fill: out ? "forwards" : "none" });
  };
  const show = () => {
    from.style.visibility = "hidden";
    back.classList.add("on");
    fly(false);
  };
  img.decode().then(show, show);
  zoomed = () => {
    zoomed = null;
    back.classList.remove("on");
    const a = fly(true);
    const done = () => {
      from.style.visibility = "";
      back.remove();
    };
    if (a) a.finished.then(done, done);
    else done();
  };
  back.onclick = zoomed;
}
document.addEventListener("keydown", (ev) => {
  if (ev.key !== "Escape" || !zoomed) return;
  ev.preventDefault();
  ev.stopPropagation();
  zoomed();
}, true);

md.renderer.rules.code_inline = (t, i) => '<code class="rounded bg-muted/70 px-1.5 py-0.5 font-mono text-xs">' + md.utils.escapeHtml(t[i].content) + "</code>";
md.renderer.rules.fence = md.renderer.rules.code_block = (t, i) =>
  '<div class="my-2 overflow-hidden rounded-md border border-border bg-surface-recessed"><pre class="px-3 py-3 overflow-x-auto font-mono text-xs"><code>' + md.utils.escapeHtml(t[i].content) + "</code></pre></div>";

const scroller = $("scroll"), chat = $("chat");
let stick = true;
scroller.addEventListener("scroll", () => {
  stick = scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight < 60;
});
function scrollToEnd() {
  stick = true;
  requestAnimationFrame(() => { scroller.scrollTop = scroller.scrollHeight; });
}
new ResizeObserver(() => { if (stick) scroller.scrollTop = scroller.scrollHeight; }).observe(chat);

function dur(s) {
  s = Math.round(s);
  return s < 60 ? s + "s" : Math.floor(s / 60) + "m " + String(s % 60).padStart(2, "0") + "s";
}

function copy(text) {
  const done = native ? window.runtime.ClipboardSetText(text) : navigator.clipboard.writeText(text);
  Promise.resolve(done).then(() => notify("Copied"), (e) => notify(e.message, true));
}

function actions(it, user) {
  const box = el("div", "relative w-full h-5" + (user ? " pr-[13px]" : ""));
  const row = el("div", "absolute top-0 flex w-max items-center gap-2 " + (user ? "right-[13px]" : "left-0 -ml-1"));
  const hover = "opacity-0 transition-opacity group-hover/message:opacity-100 group-focus-within/message:opacity-100 [@media(hover:none)]:opacity-100";
  const b = el("button", "inline-flex size-5 cursor-pointer items-center justify-center text-muted-foreground duration-150 hover:duration-0 hover:text-foreground " + hover);
  b.setAttribute("aria-label", "Copy message");
  b.append(icon("copy", "icon12"));
  b.onclick = () => copy(it.text);
  const t = el("time", "whitespace-nowrap text-xs text-subtle-foreground " + hover,
    it.at ? new Date(it.at).toLocaleString("en-US", { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" }) : "");
  row.append(...(user ? [t, b] : [b, t]));
  box.append(row);
  return box;
}

// ---- attachments ------------------------------------------------------------

const attached = []; // what goes with the next message: { name, url, path }
const uploading = () => attached.some((f) => !f.path);
const pictureName = (name) => /\.(png|jpe?g|gif|webp|svg)$/i.test(name);
const baseName = (path) => path.slice(path.lastIndexOf("/") + 1);

function fileChip(name) {
  const c = el("span", "file");
  c.append(icon("file", "icon16"), el("span", "min-w-0 truncate", name));
  return c;
}

function sentFiles(paths) {
  const box = el("div", "sent-files");
  for (const p of paths) {
    if (!pictureName(p)) {
      box.append(fileChip(baseName(p)));
      continue;
    }
    const pic = el("span", "pic");
    pic.dataset.path = p;
    pic.dataset.alt = baseName(p);
    box.append(pic);
  }
  hydrate(box);
  return box;
}

function renderFiles() {
  const box = $("files");
  box.hidden = !attached.length;
  box.replaceChildren(...attached.map((f) => {
    let c;
    if (f.url) {
      c = el("span", "thumb");
      const img = el("img");
      img.src = f.url;
      img.alt = f.name;
      c.append(img);
    } else c = fileChip(f.name);
    c.classList.toggle("uploading", !f.path);
    const x = el("button", "remove");
    x.type = "button";
    x.setAttribute("aria-label", "Remove " + f.name);
    x.append(icon("x", "icon12"));
    x.onclick = () => drop(f);
    c.append(x);
    return c;
  }));
  renderControls();
}

function drop(f) {
  const i = attached.indexOf(f);
  if (i < 0) return;
  attached.splice(i, 1);
  if (f.url) URL.revokeObjectURL(f.url);
  renderFiles();
}

function base64(blob) {
  return new Promise((ok, fail) => {
    const r = new FileReader();
    r.onload = () => ok(r.result.slice(r.result.indexOf(",") + 1));
    r.onerror = () => fail(r.error);
    r.readAsDataURL(blob);
  });
}

async function upload(file) {
  const f = { name: file.name, path: null };
  // previews are data: urls, the only kind the page's CSP lets an <img> load
  if (/^image\//.test(file.type) && file.size < 32 << 20) f.url = "data:" + file.type + ";base64," + (await base64(file));
  attached.push(f);
  renderFiles();
  // in pieces: the websocket takes messages of a few megabytes
  const step = 2 << 20;
  try {
    let path = "";
    for (let at = 0; at === 0 || at < file.size; at += step) {
      const data = await base64(file.slice(at, at + step));
      if (!attached.includes(f)) return;
      path = (await rpc.call("file.put", path ? { path, data } : { name: file.name, data })).path;
    }
    f.path = path;
    renderFiles();
  } catch (e) {
    drop(f);
    notify(file.name + ": " + e.message, true);
  }
}

$("input").addEventListener("paste", (ev) => {
  const files = [...ev.clipboardData.files];
  if (!files.length) return;
  ev.preventDefault();
  for (const file of files) upload(file);
});
$("attach").onclick = () => $("picker").click();
$("picker").onchange = () => {
  for (const file of $("picker").files) upload(file);
  $("picker").value = "";
};

function buildItem(it) {
  if (it.kind === "user") {
    const e = el("div", "user group/message flex w-full flex-col items-end");
    if (it.files && it.files.length) e.append(sentFiles(it.files));
    if (it.text) e.append(el("div", "max-w-[70%] rounded-xl border border-border-seam bg-surface-recessed px-4 py-2.5 text-sm leading-relaxed text-foreground break-words whitespace-pre-wrap [overflow-wrap:anywhere]", it.text));
    e.append(actions(it, true));
    return e;
  }
  if (it.kind === "assistant") {
    const e = el("div", "assistant group/message w-full text-sm font-normal leading-relaxed px-2");
    const body = el("div", "md max-w-none break-words text-sm leading-relaxed text-foreground");
    body.innerHTML = md.render(it.text); // markdown-it escapes raw HTML
    hydrate(body);
    e.append(body, actions(it, false));
    return e;
  }
  if (it.kind !== "work") return el("div", it.kind + " px-2 text-sm leading-5 whitespace-pre-wrap break-words " + (it.kind === "error" ? "text-destructive" : "text-subtle-foreground"), it.text);
  const e = el("div", "work rounded-md text-muted-foreground w-full");
  const head = el("button", "items-center gap-1 overflow-hidden text-left text-sm text-subtle-foreground transition-colors hover:text-muted-foreground group/toggle cursor-pointer px-2 flex w-full max-w-full justify-start py-0 leading-5");
  head.append(el("span", "label min-w-0 truncate"), icon("chevright", chev));
  head.onclick = () => {
    it.open = !(it.open ?? state.expand);
    draw();
  };
  const f = fold();
  f.firstChild.firstChild.className += " kids relative my-1 pl-3 pr-2 flex min-w-0 flex-col gap-2";
  e.append(head, f);
  return e;
}

const chev = "icon12 pointer-events-none shrink-0 text-subtle-foreground/60 chev";
function fold() {
  const f = el("div", "fold grid transition-[grid-template-rows,opacity] duration-200 ease-out"), o = el("div", "overflow-hidden min-h-0");
  o.append(el("div"));
  f.append(o);
  return f;
}

function workRow(k, ic, verb, rest, body) {
  const e = el("div", "rounded-md text-muted-foreground w-full kid");
  const head = el("button", "items-center gap-1 overflow-hidden text-left text-sm text-muted-foreground transition-colors duration-150 hover:duration-0 hover:text-foreground group/toggle cursor-pointer px-2 flex w-full max-w-full justify-start py-0 leading-5");
  const line = el("span", "inline-flex min-w-0 items-center gap-1.5 kid-line");
  line.append(icon(ic, "icon14 shrink-0"));
  line.append(el("span", "shrink-0 whitespace-pre" + (k.kind === "bash" && k.out === null ? " shimmer" : ""), verb));
  line.append(el("span", "min-w-0 truncate whitespace-pre font-medium text-foreground opacity-70", rest));
  head.append(line, icon("chevright", chev));
  const f = fold();
  f.firstChild.firstChild.append(body);
  e.append(head, f);
  e.classList.toggle("open", !!k.open);
  head.onclick = () => {
    k.open = !k.open;
    e.classList.toggle("open", k.open);
  };
  return e;
}

function fillWork(e, it, live) {
  const label = e.querySelector("button > .label");
  label.textContent = live ? "Working" : "Worked for " + dur(it.secs);
  label.classList.toggle("shimmer", live);
  const open = it.open ?? state.expand;
  e.classList.toggle("open", open);
  if (it.dirty) delete e.dataset.filled;
  if (!open || e.dataset.filled) return;
  e.dataset.filled = "1";
  const kids = e.querySelector(".kids");
  kids.replaceChildren(...it.kids.map((k) => {
    if (k.kind === "narr") {
      const e = el("div", "narr md px-2 max-w-none break-words text-sm leading-relaxed text-foreground");
      e.innerHTML = md.render(k.text);
      hydrate(e);
      return e;
    }
    if (k.kind === "think") return workRow(k, "brain", "Thought", k.text.trim().split("\n")[0], el("div", "think text-sm leading-relaxed text-muted-foreground whitespace-pre-wrap break-words", k.text));
    const body = el("div", "mt-1 mx-2 rounded-md border border-border bg-surface-recessed px-3 py-2 font-mono text-xs whitespace-pre-wrap break-words");
    body.append(el("div", "cmd text-foreground", k.text));
    if (k.out) body.append(el("div", "out mt-2", k.out));
    return workRow(k, "terminal", k.out === null ? "Running" : "Ran", k.text.replace(/\s+/g, " "), body);
  }));
}

function renderChat() {
  const kids = chat.children;
  state.items.forEach((it, i) => {
    let e = it.el;
    if (!e || (it.dirty && it.kind !== "work")) {
      const old = e;
      e = it.el = buildItem(it);
      if (it.fresh) {
        e.classList.add("arrive");
        it.fresh = false;
      }
      if (old && old.parentNode === chat) old.replaceWith(e);
    }
    if (kids[i] !== e) chat.insertBefore(e, kids[i] || null);
    if (it.kind === "work") fillWork(e, it, state.running && i === state.work);
    it.dirty = false;
  });
  while (kids.length > state.items.length) chat.lastElementChild.remove();
}

function tok(n) {
  if (n >= 1e6) return (n / 1e6).toFixed(1) + "M";
  if (n >= 1000) return Math.floor(n / 1000) + "k";
  return String(n);
}

const pctOf = (m) => (m.window > 0 ? Math.floor((m.ctx * 100) / m.window) : 0);

function renderMeter() {
  const ring = $("ring"), m = state.meter;
  ring.hidden = !state.sid || !m;
  if (ring.hidden) return;
  const pct = pctOf(m), c = state.cfg.Context || {}, len = 2 * Math.PI * 6.5;
  const colour = pct >= (c.StopPct || 95) ? "var(--afk-danger)" : pct >= (c.NudgePct || 80) ? "var(--afk-warn)" : "currentColor";
  ring.setAttribute("aria-label", "Context window " + pct + "% used");
  ring.innerHTML = '<svg viewBox="0 0 16 16" class="size-4 text-muted-foreground"><circle cx="8" cy="8" r="6.5" fill="none" stroke-width="3" class="stroke-border-hairline"/>' +
    '<circle cx="8" cy="8" r="6.5" fill="none" stroke-width="3" stroke-linecap="round" transform="rotate(-90 8 8)" stroke="' + colour + '" stroke-dasharray="' + len + '" stroke-dashoffset="' + len * (1 - Math.min(pct, 100) / 100) + '"/></svg>';
  if (pop.kind === "meter") fillMeter();
}
setInterval(() => { if (state.running) renderMeter(); }, 1000);

function fillMeter() {
  const m = state.meter;
  let secs = m.secs || 0;
  if (state.running) secs += (Date.now() - state.meterAt) / 1000;
  const g = el("div", "meter p-3 text-xs");
  for (const [k, v] of [
    ["context", pctOf(m) + "%   " + tok(m.ctx) + "/" + tok(m.window)],
    ["turn", String(m.turn)],
    ["cache", m.cache_pct + "%"],
    ["in", tok(m.in)],
    ["out", tok(m.out)],
    ["cost", "$" + (m.cost || 0).toFixed(2)],
    ["time", (secs / 60).toFixed(1) + "m"],
  ]) g.append(el("span", "text-muted-foreground", k), el("span", "tabular-nums", v));
  pop.box.replaceChildren(g);
}

let frame = 0;
function draw() {
  if (frame) return;
  frame = requestAnimationFrame(() => {
    frame = 0;
    renderChat();
    renderMeter();
    renderControls();
    $("main").classList.toggle("home", !state.sid && !state.items.length);
    $("actions").hidden = !state.sid;
    $("title").textContent = (state.info && state.info.name) || "";
    document.title = (state.info && state.info.name) || "afk";
  });
}

async function loadNames() {
  try {
    for (const p of (await rpc.call("catalog.models")) || []) for (const m of p.models) state.names[p.id + "/" + m.id] = m.name || m.id;
    draw();
  } catch {}
}

const levelName = (l) => ({ off: "Off", minimal: "Minimal", low: "Low", medium: "Medium", high: "High", xhigh: "Extra High", max: "Max" })[l] || l;

function renderControls() {
  const chip = $("model"), key = modelKey(), cut = key.indexOf("/");
  const parts = [];
  if (cut > 0) {
    parts.push(logo(key.slice(0, cut), "size-4 shrink-0"), el("span", "min-w-0 truncate", state.names[key] || key.slice(cut + 1)), el("span", "shrink-0 text-subtle-foreground", levelName(thinkingNow())));
  } else parts.push(el("span", "min-w-0 truncate", "No model"));
  parts.push(icon("chevdown", "icon14 shrink-0 text-subtle-foreground/75"));
  chip.replaceChildren(...parts);
  const send = $("send");
  const stop = state.running && !state.menu;
  if (send.dataset.kind !== (stop ? "stop" : "send")) {
    send.dataset.kind = stop ? "stop" : "send";
    send.replaceChildren(icon(send.dataset.kind));
  }
  send.setAttribute("aria-label", stop ? "Stop" : "Send");
  send.disabled = !stop && !state.menu && (uploading() || !input.value.trim() && !attached.length);
  $("sendbox").classList.toggle("opacity-50", send.disabled);
  input.placeholder = state.menu ? "" : state.sid ? "Ask for a follow-up..." : "Ask anything.";
}

// ---- popover ----------------------------------------------------------------

const pop = {
  box: $("pop"),
  kind: "",
  anchor: null,
  leave: null,
  open(kind, anchor, cls, place) {
    this.close();
    Object.assign(this, { kind, anchor, point: null });
    this.box.className = "fixed z-50 rounded-md border border-border bg-popover text-popover-foreground shadow-md outline-none overflow-hidden " + cls;
    this.box.replaceChildren();
    this.box.hidden = false;
    anchor.dataset.state = "open";
    this.place = place;
  },
  position() {
    if (!this.kind) return;
    if (this.point) {
      const b = this.box;
      b.style.left = Math.max(4, Math.min(this.point.x, innerWidth - b.offsetWidth - 4)) + "px";
      b.style.top = Math.max(4, Math.min(this.point.y, innerHeight - b.offsetHeight - 4)) + "px";
      return;
    }
    const r = this.anchor.getBoundingClientRect(), b = this.box;
    let x = r.left, y;
    if (this.place === "above") y = r.top - b.offsetHeight - 4;
    else if (this.place === "above-end") { x = r.right - b.offsetWidth; y = r.top - b.offsetHeight - 4; }
    else if (this.place === "right") { x = r.right + 6; y = r.bottom - b.offsetHeight; }
    else if (this.place === "middle") { x = (innerWidth - b.offsetWidth) / 2; y = (innerHeight - b.offsetHeight) / 2; }
    else y = r.bottom + 4;
    b.style.left = Math.max(4, Math.min(x, innerWidth - b.offsetWidth - 4)) + "px";
    b.style.top = Math.max(4 + (parseFloat(getComputedStyle(document.documentElement).getPropertyValue("--afk-top")) || 0), y) + "px";
  },
  close() {
    if (!this.kind) return;
    delete this.anchor.dataset.state;
    const leave = this.leave;
    Object.assign(this, { kind: "", anchor: null, leave: null });
    this.box.hidden = true;
    if (leave) leave();
  },
};
document.addEventListener("pointerdown", (ev) => {
  if (pop.kind && !pop.box.contains(ev.target) && !pop.anchor.contains(ev.target)) pop.close();
});
addEventListener("resize", () => pop.position());

const rowClass = "relative flex w-full cursor-default select-none items-center gap-2 rounded-sm px-2 text-xs outline-none hover:bg-state-hover hover:text-foreground transition-none py-[0.3125rem] text-left";
function menuRow(ic, label, fn) {
  const b = el("button", rowClass);
  b.type = "button";
  if (ic) b.append(icon(ic, "icon14 shrink-0"));
  b.append(el("span", "min-w-0 truncate flex-1", label));
  b.onclick = fn;
  return b;
}

// ---- model picker -----------------------------------------------------------

async function openPicker() {
  if (pop.kind === "model") return pop.close();
  let ps;
  try {
    ps = ((await rpc.call("catalog.models")) || []).filter((p) => p.models.length);
  } catch (e) {
    return notify(e.message, true);
  }
  if (!ps.length) return notify("No models: /login first", true);
  for (const p of ps) for (const m of p.models) if (m.reasoning) state.efforts[p.id + "/" + m.id] = m.efforts;
  const key = modelKey();
  let tab = ps.find((p) => key.startsWith(p.id + "/")) || ps[0], cur = -1, shown = [];
  pop.open("model", $("model"), "flex flex-col w-max min-w-64 max-w-80", "above");
  const tabs = el("div", "flex shrink-0 items-center gap-0.5 border-b border-border bg-background px-2.5 pt-1 tabs");
  const search = el("div", "shrink-0 border-b border-border px-1.5 py-1"), wrap = el("div", "relative");
  const q = el("input", "flex w-full rounded-md py-1 h-7 border-0 bg-transparent pl-8 pr-2 text-xs text-foreground outline-none");
  q.placeholder = "Search models";
  wrap.append(icon("magnify", "icon16 search-icon text-muted-foreground"), q);
  search.append(wrap);
  const listbox = el("div", "min-h-0 flex-1 overflow-y-auto overscroll-contain px-1 pb-1 pt-0 max-h-64");
  const think = el("div", "shrink-0 px-2 py-2.5 border-t border-border");
  pop.box.append(tabs, search, listbox, think);

  const pick = (it) => {
    setModel(it.id);
    renderThink();
    fillList();
  };
  function fillList() {
    const words = q.value.toLowerCase().split(/\s+/).filter(Boolean);
    shown = [];
    for (const p of words.length ? ps : [tab]) {
      for (const m of p.models) {
        const id = p.id + "/" + m.id;
        const label = m.name || m.id;
        state.names[id] = label;
        if (words.every((w) => (id + " " + label + " " + p.name).toLowerCase().includes(w))) shown.push({ id, label });
      }
    }
    if (cur >= shown.length) cur = shown.length - 1;
    const rows = [el("div", "sticky top-0 z-10 bg-background px-2 text-xs font-medium text-muted-foreground pb-[0.3125rem] pt-2", "Model")];
    shown.forEach((it, i) => {
      const b = el("button", rowClass + " justify-between" + (i === cur ? " bg-state-hover text-foreground" : ""));
      b.type = "button";
      b.setAttribute("role", "option");
      b.append(el("span", "truncate", it.label), icon("check", "icon16 shrink-0 text-subtle-foreground" + (it.id === modelKey() ? "" : " opacity-0")));
      b.onclick = () => pick(it);
      rows.push(b);
    });
    listbox.replaceChildren(...rows);
    if (cur >= 0) rows[cur + 1].scrollIntoView({ block: "nearest" });
    pop.position();
  }
  function fillTabs() {
    tabs.replaceChildren(...ps.map((p) => {
      const b = el("button", "flex items-center justify-center border-b-2 h-7 w-6 " + (p === tab ? "border-foreground text-foreground" : "border-transparent text-muted-foreground hover:text-foreground"));
      b.type = "button";
      b.title = p.name;
      b.append(logo(p.id, "size-4"));
      b.onclick = () => {
        tab = p;
        q.value = "";
        cur = -1;
        fillTabs();
        fillList();
      };
      return b;
    }));
  }
  function renderThink() {
    const e = state.efforts[modelKey()];
    const ls = e && e.length ? ["off", ...e] : levels;
    const group = el("div", "items-center justify-center flex flex-wrap gap-1");
    for (const l of ls) {
      const b = el("button", "inline-flex items-center justify-center bg-transparent h-6 min-w-0 flex-auto shrink-0 whitespace-nowrap rounded-sm px-1 text-xs font-normal shadow-none hover:bg-state-hover hover:text-foreground data-[state=on]:bg-state-active data-[state=on]:text-foreground transition-none", levelName(l));
      b.type = "button";
      b.dataset.state = l === thinkingNow() ? "on" : "off";
      b.dataset.level = l;
      b.onclick = () => {
        setThinking(l);
        renderThink();
      };
      group.append(b);
    }
    think.replaceChildren(el("div", "text-xs font-medium text-muted-foreground mb-2 px-1", "Reasoning"), group);
  }
  q.oninput = () => {
    cur = q.value ? 0 : -1;
    fillList();
  };
  q.onkeydown = (ev) => {
    if (ev.key === "ArrowDown" || ev.key === "ArrowUp") {
      ev.preventDefault();
      if (shown.length) cur = (cur + (ev.key === "ArrowDown" ? 1 : -1) + shown.length) % shown.length;
      fillList();
    } else if (ev.key === "Enter") {
      ev.preventDefault();
      if (shown[cur]) pick(shown[cur]);
      pop.close();
    }
  };
  pop.leave = () => { if (!mobile.matches) input.focus(); };
  fillTabs();
  renderThink();
  fillList();
  if (!mobile.matches && !matchMedia("(pointer: coarse)").matches) q.focus();
}

// ---- themes -----------------------------------------------------------------

function swatches(name) {
  const s = el("span", "swatch");
  for (const c of themes[name].swatch) {
    const sw = el("i");
    sw.style.background = c;
    s.append(sw);
  }
  return s;
}

function openSettings() {
  if (pop.kind === "settings") return pop.close();
  pop.open("settings", $("settings"), "p-1 w-52", "above");
  let choice = state.cfg.Theme;
  const names = Object.keys(themes), rows = [];
  const mark = () => rows.forEach((b, i) => b.classList.toggle("bg-state-hover", names[i] === choice));
  const preview = (t) => {
    choice = t;
    applyTheme(t);
    mark();
  };
  pop.box.append(el("div", "px-2 pt-1 pb-[0.3125rem] text-xs font-medium text-muted-foreground", "Theme"));
  for (const t of names) {
    const b = menuRow("", t, () => {
      preview(t);
      pop.close();
    });
    b.dataset.theme = t;
    b.append(swatches(t));
    b.onpointerenter = () => preview(t);
    b.onfocus = () => preview(t);
    rows.push(b);
    pop.box.append(b);
  }
  pop.box.append(el("div", "my-1 border-t border-sidebar-border"), menuRow("key", "Login", () => {
    pop.close();
    drawer(false);
    run("/login");
  }));
  pop.box.onkeydown = (ev) => {
    if (ev.key !== "ArrowDown" && ev.key !== "ArrowUp") return;
    ev.preventDefault();
    const i = (names.indexOf(choice) + (ev.key === "ArrowDown" ? 1 : -1) + names.length) % names.length;
    rows[i].focus();
  };
  // whatever is on screen when the list goes away is the choice, as in the TUI
  pop.leave = () => {
    pop.box.onkeydown = null;
    if (choice !== state.cfg.Theme) setTheme(choice);
  };
  mark();
  pop.position();
  const at = rows[Math.max(0, names.indexOf(choice))];
  if (!matchMedia("(pointer: coarse)").matches) at.focus();
}

// ---- sessions ---------------------------------------------------------------

function ago(unix) {
  const s = Date.now() / 1000 - unix;
  if (s < 60) return "now";
  if (s < 3600) return Math.floor(s / 60) + "m";
  if (s < 172800) return Math.floor(s / 3600) + "h";
  return Math.floor(s / 86400) + "d";
}

function regen(id) {
  const s = state.sessions.find((x) => x.id === id);
  if (!s || s.naming) return;
  s.naming = true;
  renderSessions();
  rpc.call("session.regen", { id }).catch((e) => {
    s.naming = false;
    renderSessions();
    notify(e.message, true);
  });
}

let renaming = "";

function renderSessions() {
  if (renaming) return;
  $("sessions").replaceChildren(...state.sessions.map((s) => {
    const on = s.id === state.sid;
    const row = el("div", "session bb-sidebar-hover-actions-row group/thread-row flex w-full items-center gap-2 rounded-md pr-0 text-sm transition-none relative h-[var(--bb-sidebar-row-height)] cursor-pointer text-sidebar-foreground hover:bg-sidebar-accent hover:text-sidebar-accent-foreground bb-sidebar-accent-row select-none" + (on ? " on bg-sidebar-accent text-sidebar-accent-foreground" : ""));
    row.style.paddingLeft = "8px";
    const left = el("span", "relative flex min-w-0 flex-1 items-center gap-2 self-stretch");
    left.append(icon(sessionIcons[s.icon] || "chat", "icon16 text-muted-foreground"), el("span", "name min-w-0 truncate whitespace-pre" + (s.naming ? " shimmer" : ""), s.naming ? "naming" : s.name || "unnamed"));
    const slot = el("span", "relative shrink-0 h-7 w-7");
    if (s.running || (on && state.running)) {
      const spin = el("span", "absolute inset-0 flex items-center justify-center text-subtle-foreground");
      spin.append(icon("run", "icon16 spin running"));
      slot.append(spin);
    }
    row.append(left, slot);
    row.onclick = () => openSession(s.id);
    row.oncontextmenu = (ev) => {
      ev.preventDefault();
      sessionMenu(s, row, ev.clientX, ev.clientY);
    };
    return row;
  }));
}

function sessionMenu(s, row, x, y) {
  pop.open("session", row, "p-1 min-w-44", "");
  pop.point = { x, y };
  pop.box.append(
    menuRow("edit", "Rename", () => { pop.close(); rename(s, row); }),
    menuRow("refresh", "Regenerate name", () => { pop.close(); regen(s.id); }),
  );
  pop.position();
}

function rename(s, row) {
  renaming = s.id;
  const name = row.querySelector(".name");
  const box = el("input", "rename min-w-0 flex-1 rounded-sm bg-background px-1 text-sm text-foreground outline-none");
  box.value = s.name;
  box.onclick = (ev) => ev.stopPropagation();
  name.replaceWith(box);
  const end = (save) => {
    if (renaming !== s.id) return;
    renaming = "";
    const v = box.value.trim();
    if (save && v && v !== s.name) {
      rpc.call("session.rename", { id: s.id, name: v, icon: s.icon }).catch((e) => notify(e.message, true));
      s.name = v;
      if (s.id === state.sid && state.info) state.info.name = v;
    }
    renderSessions();
    draw();
  };
  box.onkeydown = (ev) => {
    if (ev.isComposing) return;
    ev.stopPropagation();
    if (ev.key === "Enter") end(true);
    else if (ev.key === "Escape") end(false);
  };
  box.onblur = () => end(true);
  setTimeout(() => {
    box.focus();
    box.select();
  });
}

// ---- panel ------------------------------------------------------------------

const commands = [
  ["/login", "sign in with an API key or an account"],
  ["/model", "switch model"],
  ["/thinking", "set thinking level"],
  ["/theme", "change theme"],
  ["/compact", "ask the model to compact its context"],
  ["/sessions", "switch to another session"],
  ["/usage", "subscription limits"],
  ["/clear", "clear the screen"],
];
const themes = {
  dark: { dark: true, swatch: ["#a78bfa", "#86efac", "#fcd34d", "#f87171"], warn: "#fcd34d", danger: "#f87171" },
  light: { dark: false, swatch: ["#6d28d9", "#15803d", "#b45309", "#b91c1c"], warn: "#b45309", danger: "#b91c1c" },
  gray: { dark: true, canvas: "#17181a", ink: "#c9ccd1", swatch: ["#98a2b3", "#9bb5a3", "#c2b38c", "#c48d8d"], warn: "#c2b38c", danger: "#c48d8d" },
  mono: { dark: true, canvas: "#111111", ink: "#e4e4e7", swatch: ["#e4e4e7", "#a1a1aa", "#71717a", "#52525b"], warn: "#e4e4e7", danger: "#e4e4e7" },
};
const levels = ["off", "minimal", "low", "medium", "high", "xhigh"];
const compactAsk = "Your context is being compacted: write what must survive into a summary file and run `afk compact --summary FILE --keep N`.";

function applyTheme(name) {
  if (!themes[name]) name = "dark";
  const t = themes[name], root = document.documentElement;
  root.dataset.theme = name;
  root.classList.toggle("dark", t.dark);
  for (const k of ["canvas", "ink"]) {
    if (t[k]) root.style.setProperty("--" + k, t[k]);
    else root.style.removeProperty("--" + k);
  }
  root.style.setProperty("--afk-warn", t.warn);
  root.style.setProperty("--afk-danger", t.danger);
  const bg = getComputedStyle(document.body).backgroundColor;
  document.querySelector('meta[name="theme-color"]').content = bg;
  if (window.afkAndroid) {
    // the computed colour can be oklch; a canvas turns it into the rgb android wants
    const c = el("canvas").getContext("2d", { willReadFrequently: true });
    c.fillStyle = bg;
    c.fillRect(0, 0, 1, 1);
    window.afkAndroid.theme(t.dark, ...c.getImageData(0, 0, 1, 1).data.slice(0, 3));
  }
}

const input = $("input"), secret = $("secret"), panel = $("panel"), list = $("list");

function fit() {
  input.style.height = "0";
  input.style.height = input.scrollHeight + "px";
}

function paletteMatches() {
  const v = input.value;
  if (state.menu || !v.startsWith("/") || /\s/.test(v)) return [];
  return commands.filter((c) => c[0].startsWith(v));
}

function openMenu(kind, cmd, items, sel) {
  state.menu = { kind, cmd, items, cur: 0, stage: "" };
  const i = visible().filter(selectable).findIndex((it) => it.id === sel);
  if (i > 0) state.menu.cur = i;
  renderPanel(true);
}

function closeMenu() {
  state.menu = null;
  setStage();
  input.value = "";
  fit();
  renderPanel();
}

const selectable = (it) => !it.header;

function visible() {
  const mn = state.menu;
  const words = input.value.slice(mn.cmd.length).toLowerCase().split(/\s+/).filter(Boolean);
  const out = [];
  let header = null, shown = false;
  for (const it of mn.items) {
    if (it.header) {
      header = it;
      shown = false;
      continue;
    }
    const hay = (it.label + " " + it.id + " " + (header ? header.label : "")).toLowerCase();
    if (!words.every((w) => hay.includes(w))) continue;
    if (header && !shown) {
      out.push(header);
      shown = true;
    }
    out.push(it);
  }
  return out;
}

function setStage() {
  const key = state.menu && state.menu.stage === "apikey";
  secret.hidden = !key;
  input.hidden = key;
  secret.value = "";
  if (key) secret.focus();
  else input.focus();
}

function openLink(url) {
  if (!/^https?:\/\//.test(url)) return;
  if (native) window.runtime.BrowserOpenURL(url);
  else window.open(url, "_blank", "noopener");
}
document.addEventListener("click", (ev) => {
  const a = ev.target.closest("a[href]");
  if (!a) return;
  ev.preventDefault();
  openLink(a.href);
});

function renderPanel(opening) {
  const mn = state.menu, rows = [];
  let selected = null;
  const say = () => el("div", "say px-2 py-1.5 text-xs leading-relaxed text-muted-foreground break-words");
  const row = (on) => {
    const b = el("button", "item " + rowClass + (on ? " sel bg-state-hover text-foreground" : ""));
    b.type = "button";
    return b;
  };
  if (!mn) {
    paletteMatches().forEach((c, i) => {
      const b = row(i === state.pal);
      b.append(el("span", "label shrink-0", c[0]), el("span", "hint min-w-0 truncate text-subtle-foreground", c[1]));
      b.onclick = () => run(c[0]);
      if (i === state.pal) selected = b;
      rows.push(b);
    });
  } else if (mn.stage === "apikey") {
    const d = say();
    d.textContent = "Paste your " + mn.target.label + " API key";
    rows.push(d);
  } else if (mn.stage === "confirm") {
    const d = say();
    d.textContent = "Signing in to " + mn.target.label + " with a subscription uses that vendor's own client identity. This may violate the provider's terms of service and the account can be suspended.";
    d.append(el("div", "ask mt-2 text-foreground", ["Type YES to continue", "Type SURE", "Type 100% to sign in"][mn.confirm]));
    rows.push(d);
  } else if (mn.stage === "oauth") {
    const d = say();
    if (!mn.url) d.append(el("span", "shimmer", "starting"));
    else {
      const a = el("a", "underline underline-offset-2 text-foreground", mn.url);
      a.href = mn.url;
      d.append(a);
      if (mn.code) {
        const c = el("div", "ask mt-2", "and enter ");
        c.append(el("code", "rounded bg-muted/70 px-1.5 py-0.5 font-mono text-xs text-foreground", mn.code));
        d.append(c);
      }
    }
    rows.push(d);
  } else {
    let n = 0;
    for (const it of visible()) {
      if (it.header) {
        rows.push(el("div", "head px-2 pt-2 pb-[0.3125rem] text-xs font-medium text-muted-foreground", it.label));
        continue;
      }
      const i = n++;
      const b = row(i === mn.cur);
      if (mn.kind === "login") {
        b.classList.add(it.active ? "on" : "off");
        b.append(logo(it.provider, "size-3.5 shrink-0"));
      }
      b.append(el("span", "label min-w-0 truncate flex-1", it.label));
      if (it.hint) b.append(el("span", "hint shrink-0 text-subtle-foreground", it.hint));
      if (mn.kind === "login" && it.active) b.append(icon("check", "icon16 shrink-0 text-subtle-foreground"));
      if (mn.kind === "theme") {
        b.append(swatches(it.id));
        b.onpointermove = () => {
          if (state.menu !== mn || mn.cur === i) return;
          mn.cur = i;
          renderPanel();
        };
      }
      b.onclick = () => choose(it);
      if (i === mn.cur) {
        selected = b;
        if (mn.kind === "theme") applyTheme(it.id); // live preview
      }
      rows.push(b);
    }
  }
  if (rows.length) list.replaceChildren(...rows);
  panel.classList.toggle("open", rows.length > 0);
  if (selected) requestAnimationFrame(() => selected.scrollIntoView({ block: opening ? "center" : "nearest" }));
  renderControls();
}

function resetsIn(unix) {
  const m = Math.ceil((unix - Date.now() / 1000) / 60);
  if (m <= 0) return "now";
  if (m < 60) return m + "m";
  if (m < 1440) return Math.floor(m / 60) + "h " + (m % 60) + "m";
  return Math.floor(m / 1440) + "d " + Math.floor((m % 1440) / 60) + "h";
}

const limits = { open: false, data: null, tab: "", gen: 0 };

function showLimits(open) {
  limits.open = open;
  $("limits").hidden = !open;
  $("usage").setAttribute("aria-expanded", String(open));
  $("usage").classList.toggle("bg-sidebar-accent", open);
  if (!open) return;
  if (mobile.matches) drawer(true);
  else if ($("side").dataset.collapsible) collapse(false);
  renderLimits();
  loadLimits();
}

async function loadLimits() {
  const gen = ++limits.gen;
  limits.loading = true;
  renderLimits();
  try {
    const u = (await rpc.call("usage")) || [];
    if (gen !== limits.gen) return;
    limits.data = u;
  } catch (e) {
    if (gen !== limits.gen) return;
    notify(e.message, true);
  }
  limits.loading = false;
  renderLimits();
}

function renderLimits() {
  const box = $("limits"), list = limits.data || [];
  if (!list.some((u) => u.provider === limits.tab)) limits.tab = "";
  const head = el("div", "flex h-9 min-w-0 shrink-0 items-center gap-1 border-b border-sidebar-border px-1.5");
  const tabs = el("div", "flex min-w-0 flex-1 items-center gap-0.5 overflow-x-auto");
  const tab = (id, title) => {
    const on = id === limits.tab;
    const b = el("button", "relative flex h-6 shrink-0 cursor-pointer items-center justify-center rounded-md " + (id ? "w-7 " : "px-2 ") + (on ? "bg-sidebar-accent text-sidebar-foreground" : "text-muted-foreground hover:text-sidebar-foreground"));
    b.title = title;
    b.append(id ? logo(id, "size-3.5") : el("span", "text-2xs font-medium", "All"));
    b.onclick = () => {
      limits.tab = id;
      renderLimits();
    };
    tabs.append(b);
  };
  tab("", "All");
  for (const u of list) tab(u.provider, u.name);
  const act = "flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-md text-muted-foreground hover:bg-sidebar-accent hover:text-sidebar-foreground";
  const reload = el("button", act);
  reload.setAttribute("aria-label", "Reload usage");
  reload.append(icon("refresh", "icon14" + (limits.loading ? " spin-fast" : "")));
  reload.onclick = loadLimits;
  const close = el("button", act);
  close.setAttribute("aria-label", "Close usage");
  close.append(icon("chevdown"));
  close.onclick = () => showLimits(false);
  head.append(tabs, reload, close);

  const body = el("div", "min-h-0 overflow-y-auto p-2.5");
  const note = (text, cls) => body.append(el("p", "text-2xs text-subtle-foreground" + (cls || ""), text));
  if (!limits.data) note(limits.loading ? "fetching" : "unavailable", limits.loading ? " shimmer" : "");
  else if (!list.length) note("no subscription signed in");
  else {
    body.append(el("p", "mb-2 text-2xs font-medium text-subtle-foreground", "Quota used"));
    const grid = el("div", "limits-grid");
    const num = (v) => (Number.isInteger(v) ? String(v) : v.toFixed(2));
    const amount = (v, unit) => (unit === "$" ? "$" + num(v) : num(v) + (unit ? " " + unit : ""));
    for (const u of list) {
      if (limits.tab && u.provider !== limits.tab) continue;
      const sec = el("section", "usage limits-section border-t border-sidebar-border");
      const h = el("div", "limits-full flex h-5 min-w-0 items-center gap-1.5");
      h.append(logo(u.provider, "size-3 shrink-0"), el("h3", "min-w-0 flex-1 truncate text-2xs font-medium text-sidebar-foreground", u.name));
      if (u.plan) h.append(el("span", "shrink-0 rounded-sm bg-sidebar-border/60 px-1 py-0.5 text-2xs leading-none text-subtle-foreground", u.plan));
      sec.append(h);
      if (u.error) sec.append(el("div", "err limits-full text-2xs break-words", u.error));
      for (const w of u.windows || []) {
        const p = w.used_pct;
        let detail = "";
        if (w.limit > 0) detail = amount(w.used || 0, w.unit === "$" ? "$" : "") + " / " + amount(w.limit, w.unit);
        else if (p < 0) detail = amount(w.used || 0, w.unit);
        const reset = w.resets > 0 ? resetsIn(w.resets) : "";
        const row = el("div", "win limits-row text-2xs");
        row.title = [w.label, detail, reset && "resets in " + reset].filter(Boolean).join(", ");
        row.append(el("span", "max-w-20 truncate text-subtle-foreground", w.label));
        if (p >= 0) {
          const bar = el("span", "h-1 min-w-0 overflow-hidden rounded-full bg-sidebar-border"), fill = el("span", "fill block h-full rounded-full bg-primary" + (p >= 90 ? " bad" : p >= 70 ? " warn" : ""));
          fill.style.width = Math.max(2, Math.min(100, p)) + "%";
          bar.append(fill);
          row.append(bar, el("span", "text-right tabular-nums text-sidebar-foreground", Math.round(p) + "%"));
        } else {
          row.append(el("span", "limits-wide min-w-0 truncate text-right tabular-nums text-sidebar-foreground", detail));
        }
        row.append(el("span", "text-right tabular-nums text-subtle-foreground", reset));
        sec.append(row);
      }
      grid.append(sec);
    }
    body.append(grid);
  }
  box.replaceChildren(head, body);
}

function sessionItems() {
  return [{ id: "new", label: "new" }].concat(state.sessions.map((s) => ({
    id: s.id,
    label: s.naming ? "naming" : s.name || "unnamed",
    hint: s.running ? "running" : ago(s.updated),
  })));
}

let request = 0;
async function run(name, arg) {
  const mine = ++request;
  state.menu = null;
  const keep = () => {
    input.value = name + " " + (arg || "");
    fit();
    input.focus();
  };
  try {
    switch (name) {
      case "/login": {
        keep();
        const ps = (await rpc.call("auth.list")) || [];
        if (mine !== request) return;
        const row = (p) => ({
          id: (p.account ? "acc:" : "api:") + p.id,
          provider: p.id,
          label: p.name,
          account: p.account,
          active: p.has,
          hint: p.has && !p.stored && p.env && p.env.length ? "$" + p.env[0] : "",
        });
        const api = ps.filter((p) => !p.account).map(row), acc = ps.filter((p) => p.account).map(row);
        openMenu("login", name, [{ header: true, label: "API" }, ...api, { header: true, label: "Account" }, ...acc]);
        return;
      }
      case "/model":
        closeMenu();
        return openPicker();
      case "/thinking": {
        keep();
        const e = state.efforts[modelKey()];
        const ls = e && e.length ? ["off", ...e] : levels;
        openMenu("thinking", name, ls.map((l) => ({ id: l, label: l })), thinkingNow());
        return;
      }
      case "/theme":
        keep();
        openMenu("theme", name, Object.keys(themes).map((t) => ({ id: t, label: t })), state.cfg.Theme);
        return;
      case "/sessions":
        keep();
        openMenu("sessions", name, sessionItems(), state.sid);
        return;
      case "/usage":
        closeMenu();
        return showLimits(true);
      case "/compact":
        closeMenu();
        if (state.sid && !state.running) submit(compactAsk);
        return;
      case "/clear":
        closeMenu();
        state.items = [];
        state.work = -1;
        draw();
        return;
      default:
        closeMenu();
        notify("Unknown command " + name, true);
    }
  } catch (e) {
    closeMenu();
    notify(e.message, true);
  }
}

function remember(key, value) {
  return rpc.call("config.set", { key, value }).catch((e) => notify(e.message, true));
}

function setModel(id) {
  const cut = id.indexOf("/"), provider = id.slice(0, cut), model = id.slice(cut + 1);
  state.cfg.Model = id;
  remember("model", id);
  if (state.sid) {
    Object.assign(state.info, { provider, model });
    rpc.call("session.model", { id: state.sid, provider, model }).catch((e) => notify(e.message, true));
  }
  draw();
}

function setThinking(level) {
  state.cfg.Thinking = level;
  remember("thinking", level);
  if (state.sid) {
    state.info.thinking = level;
    rpc.call("session.thinking", { id: state.sid, level }).catch((e) => notify(e.message, true));
  }
  draw();
}

function setTheme(name) {
  state.cfg.Theme = name;
  applyTheme(name);
  remember("theme", name);
}

function choose(it) {
  const mn = state.menu;
  if (mn.kind === "login") {
    Object.assign(mn, { stage: it.account ? "confirm" : "apikey", target: { id: it.provider, label: it.label }, confirm: 0 });
    input.value = "";
    fit();
    setStage();
    return renderPanel();
  }
  closeMenu();
  switch (mn.kind) {
    case "thinking":
      return setThinking(it.id);
    case "theme":
      return setTheme(it.id);
    case "sessions":
      return openSession(it.id);
  }
}

const confirmWords = ["YES", "SURE", "100%"];

async function submitStage() {
  const mn = state.menu;
  if (mn.stage === "apikey") {
    const key = secret.value.trim();
    if (!key) return;
    closeMenu();
    try {
      await rpc.call("auth.set", { provider: mn.target.id, key });
      notify(mn.target.label + " key saved");
      loadNames();
    } catch (e) {
      notify(e.message, true);
    }
  } else if (mn.stage === "confirm") {
    const v = input.value.trim();
    input.value = "";
    if (v !== confirmWords[mn.confirm]) {
      closeMenu();
      return notify("Sign-in cancelled", true);
    }
    if (++mn.confirm < confirmWords.length) return renderPanel();
    Object.assign(mn, { stage: "oauth", url: "", code: "" });
    renderPanel();
    try {
      const res = await rpc.call("auth.oauth.start", { provider: mn.target.id });
      if (state.menu !== mn) return;
      Object.assign(mn, { url: res.url, code: res.code });
      renderPanel();
      openLink(res.url);
    } catch (e) {
      if (state.menu === mn) closeMenu();
      notify(e.message, true);
    }
  }
}

function escape() {
  if (pop.kind) return pop.close();
  const mn = state.menu;
  if (mn && mn.kind === "theme") setTheme(document.documentElement.dataset.theme);
  if (mn && mn.stage === "oauth") rpc.call("auth.oauth.cancel", { provider: mn.target.id }).catch(() => {});
  if (mn || input.value.startsWith("/")) {
    request++;
    closeMenu();
  } else interrupt();
}

function move(d) {
  const mn = state.menu;
  if (mn) {
    if (mn.stage) return false;
    const n = visible().filter(selectable).length;
    if (n) mn.cur = (mn.cur + d + n) % n;
  } else {
    const n = paletteMatches().length;
    if (!n) return false;
    state.pal = (state.pal + d + n) % n;
  }
  renderPanel();
  return true;
}

function enter() {
  const mn = state.menu;
  if (mn) {
    if (mn.stage === "oauth") return;
    if (mn.stage) return submitStage();
    const it = visible().filter(selectable)[mn.cur];
    if (it) choose(it);
    return;
  }
  const matches = paletteMatches();
  if (matches.length) return run(matches[state.pal][0]);
  const text = input.value.trim();
  if (text.startsWith("/")) {
    const sp = text.indexOf(" ");
    return run(sp < 0 ? text : text.slice(0, sp), sp < 0 ? "" : text.slice(sp + 1).trim());
  }
  if (text || attached.length) submit(text);
}

function onKey(ev) {
  if (ev.isComposing) return;
  const mn = state.menu;
  switch (ev.key) {
    case "Enter":
      if (ev.shiftKey || ev.ctrlKey || ev.altKey) {
        if (ev.target === input && !ev.shiftKey) {
          input.setRangeText("\n", input.selectionStart, input.selectionEnd, "end");
          fit();
          ev.preventDefault();
        }
        return;
      }
      // a touch keyboard's Enter is a newline; the send button sends
      if (matchMedia("(pointer: coarse)").matches && !mn && !input.value.startsWith("/")) return;
      ev.preventDefault();
      return enter();
    case "ArrowUp":
      if (move(-1)) ev.preventDefault();
      return;
    case "ArrowDown":
      if (move(1)) ev.preventDefault();
      return;
    case "Escape":
      ev.preventDefault();
      return escape();
    case "Tab": {
      if (ev.shiftKey || ev.target !== input) return;
      ev.preventDefault();
      const matches = paletteMatches();
      if (matches.length) {
        input.value = matches[state.pal][0];
        return renderPanel();
      }
      if (mn) return;
      state.expand = !state.expand;
      for (const it of state.items) delete it.open;
      return draw();
    }
    case "r":
      if (mn && mn.kind === "sessions" && input.value === mn.cmd + " " && !ev.ctrlKey && !ev.metaKey) {
        const it = visible().filter(selectable)[mn.cur];
        ev.preventDefault();
        if (it && it.id !== "new") regen(it.id);
      }
  }
}

input.addEventListener("keydown", onKey);
secret.addEventListener("keydown", onKey);
input.addEventListener("input", () => {
  fit();
  const mn = state.menu;
  if (mn && !mn.stage) {
    if (!input.value.startsWith(mn.cmd + " ")) {
      request++;
      state.menu = null;
    } else mn.cur = 0;
  }
  state.pal = 0;
  renderPanel();
});

// ---- chrome -----------------------------------------------------------------

function notify(text, bad) {
  const t = el("div", "toast" + (bad ? " bad" : ""), text);
  const box = $("toasts");
  box.append(t);
  while (box.children.length > 3) box.firstElementChild.remove();
  setTimeout(() => {
    t.classList.add("gone");
    setTimeout(() => t.remove(), 300);
  }, 3600);
}

const mobile = matchMedia("(max-width: 767px)");

async function openPhone() {
  if (pop.kind === "phone") return pop.close();
  pop.open("phone", $("phone"), "p-3 w-64", "above");
  const show = (st) => {
    if (pop.kind !== "phone") return;
    const btn = (label, on) => {
      const b = el("button", "mt-3 flex h-8 w-full cursor-pointer items-center justify-center rounded-md border border-border text-xs text-foreground hover:bg-state-hover", label);
      b.onclick = () => {
        b.disabled = true;
        rpc.call("phone.set", { on }).then(show, (e) => {
          b.disabled = false;
          notify(e.message, true);
        });
      };
      return b;
    };
    const parts = [el("div", "text-xs font-medium text-muted-foreground", "Phone")];
    if (st.on && st.qr) {
      const img = el("img", "qr mt-3");
      img.alt = "Pairing code";
      img.src = st.qr;
      parts.push(img, el("p", "mt-3 text-xs text-muted-foreground", "Scan it in the afk app, on the same network."), btn("Turn off", false));
    } else {
      if (st.error) parts.push(el("p", "mt-2 text-xs err-text break-words", st.error));
      parts.push(el("p", "mt-2 text-xs text-muted-foreground", "Opens port 7718 on your network. Whoever scans the code can run commands on this computer."), btn("Turn on", true));
    }
    pop.box.replaceChildren(...parts);
    pop.position();
  };
  try {
    show(await rpc.call("phone.get"));
  } catch (e) {
    pop.close();
    notify(e.message, true);
  }
}
function drawer(open) {
  if (open) $("main").dataset.sidebarShelf = "open";
  else delete $("main").dataset.sidebarShelf;
  $("shell").classList.toggle("drawer", open);
}

function collapse(on) {
  $("side").dataset.collapsible = on ? "offcanvas" : "";
  $("shell").classList.toggle("collapsed", on);
}
$("toggle").onclick = () => (mobile.matches ? drawer(false) : collapse(true));
$("show").onclick = () => (mobile.matches ? drawer(true) : collapse(false));
$("main").addEventListener("pointerdown", (ev) => {
  if (!$("main").dataset.sidebarShelf || ev.pointerType === "touch") return;
  ev.preventDefault();
  ev.stopPropagation();
  drawer(false);
}, true);
// the drawer follows the finger: right to open, left (or a tap beside it) to close
let swipe = null;
$("shell").addEventListener("touchstart", (ev) => {
  swipe = null;
  if (!mobile.matches || ev.touches.length !== 1 || pop.kind) return;
  const open = !!$("main").dataset.sidebarShelf, t = ev.touches[0];
  if (!open) {
    if (ev.target === document.activeElement) return;
    for (let e = ev.target; e && e !== $("shell"); e = e.parentElement) {
      if (e.scrollWidth > e.clientWidth + 1 && /auto|scroll/.test(getComputedStyle(e).overflowX)) return;
    }
  }
  swipe = { open, x: t.clientX, y: t.clientY, px: t.clientX, pt: ev.timeStamp, v: 0, on: false, pos: 0, w: $("side").querySelector('[data-sidebar="panel"]').offsetWidth };
}, { passive: true });
$("shell").addEventListener("touchmove", (ev) => {
  if (!swipe) return;
  const t = ev.touches[0], dx = t.clientX - swipe.x, dy = t.clientY - swipe.y;
  if (!swipe.on) {
    if (Math.abs(dx) < 8 && Math.abs(dy) < 8) return;
    if (Math.abs(dx) < Math.abs(dy) * 1.2 || (dx > 0) === swipe.open || !ev.cancelable) {
      swipe = null;
      return;
    }
    swipe.on = true;
    $("shell").classList.add("drawer");
    $("main").style.transition = "none";
  }
  ev.preventDefault();
  if (ev.timeStamp > swipe.pt) swipe.v = (t.clientX - swipe.px) / (ev.timeStamp - swipe.pt);
  Object.assign(swipe, { px: t.clientX, pt: ev.timeStamp, pos: Math.max(0, Math.min(swipe.w, (swipe.open ? swipe.w : 0) + dx)) });
  $("main").style.translate = swipe.pos + "px 0";
}, { passive: false });
function settle(ev) {
  const s = swipe;
  swipe = null;
  if (!s) return;
  if (!s.on) {
    if (s.open && ev.type === "touchend" && $("main").contains(ev.target)) {
      ev.preventDefault();
      drawer(false);
    }
    return;
  }
  if (ev.cancelable) ev.preventDefault();
  $("main").style.transition = $("main").style.translate = "";
  drawer(Math.abs(s.v) > 0.3 ? s.v > 0 : s.pos > s.w / 2);
}
$("shell").addEventListener("touchend", settle);
$("shell").addEventListener("touchcancel", settle);

// android's back closes what is open before it leaves the app
window.afkBack = () => {
  if (zoomed) zoomed();
  else if (pop.kind) pop.close();
  else if (state.menu || input.value.startsWith("/")) escape();
  else if ($("main").dataset.sidebarShelf) drawer(false);
  else return false;
  return true;
};

$("new").onclick = () => {
  drawer(false);
  newSession();
};
$("usage").onclick = () => showLimits(!limits.open);
$("phone").onclick = openPhone;
if (window.afkAndroid) {
  window.afkInsets = () => {
    const [top, bottom] = window.afkAndroid.insets().split(",");
    document.documentElement.style.setProperty("--afk-top", top + "px");
    document.documentElement.style.setProperty("--afk-bottom", bottom + "px");
  };
  window.afkInsets();
  $("phone").hidden = true;
  $("rescan").hidden = false;
  $("rescan").onclick = () => window.afkAndroid.scan();
}
$("settings").onclick = openSettings;
$("model").onclick = openPicker;
$("ring").onclick = () => {
  if (pop.kind === "meter") return pop.close();
  pop.open("meter", $("ring"), "", "above-end");
  fillMeter();
  pop.position();
};
$("actions").onclick = () => {
  if (pop.kind === "actions") return pop.close();
  pop.open("actions", $("actions"), "p-1 min-w-44", "below");
  pop.box.append(
    menuRow("refresh", "Regenerate name", () => { pop.close(); regen(state.sid); }),
    menuRow("compact", "Compact", () => { pop.close(); run("/compact"); }),
  );
  pop.position();
};
document.addEventListener("keydown", (ev) => {
  if (ev.key === "Escape" && pop.kind && ev.target !== input) pop.close();
});
$("composer").onsubmit = (ev) => {
  ev.preventDefault();
  if (state.running && !state.menu) return interrupt();
  if (state.menu || input.value.trim() || attached.length) enter();
};
$("composer").onclick = (ev) => {
  if (ev.target === $("composer") && !input.hidden) input.focus();
};
$("reconnect").onclick = connect;

window.addEventListener("load", () => {
  if (native) {
    window.runtime.EventsOn("rpc", (line) => rpc.receive(line));
    window.runtime.EventsOn("closed", (gen) => { if (gen === nativeGen) lost(); });
  }
  connect();
  draw();
});
