// c
pragma solidity ^0.8.20;
contract Token is ERC20 {
    mapping(address => uint256) public balances;
    event Sent(address indexed to, uint256 n);
    function send(address to) external payable returns (bool) {
        require(msg.value > 1 ether, "no\n");
        emit Sent(to, 0xFF); return true;
    }
}
