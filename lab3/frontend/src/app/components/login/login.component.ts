import { Component } from '@angular/core';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import { AuthService, LoginRequest } from '../../services/auth.service';

@Component({
  selector: 'app-login',
  standalone: true,
  imports: [CommonModule, FormsModule],
  template: `
    <div class="login-container">
      <div class="login-card">
        <h1>Система обліку успішності</h1>
        
        <div class="tabs">
          <button 
            [class.active]="activeTab === 'login'" 
            (click)="activeTab = 'login'">
            Вхід
          </button>
          <button 
            [class.active]="activeTab === 'register'" 
            (click)="activeTab = 'register'">
            Реєстрація
          </button>
        </div>

        <div *ngIf="activeTab === 'login'" class="form">
          <h3>Вхід в систему</h3>
          <form (ngSubmit)="onLogin()">
            <div class="form-group">
              <label>Email:</label>
              <input type="email" [(ngModel)]="loginData.email" name="email" required>
            </div>
            <div class="form-group">
              <label>Пароль:</label>
              <input type="password" [(ngModel)]="loginData.password" name="password" required>
            </div>
            <button type="submit" class="btn-primary">Увійти</button>
          </form>

          <div class="test-users">
            <h4>Тестові користувачі:</h4>
            <button (click)="quickLogin('admin@example.com', 'admin123')" class="btn-test">
              👨‍💼 Адмін
            </button>
            <button (click)="quickLogin('oleksandr@example.com', 'teacher123')" class="btn-test">
              👨‍🏫 Викладач
            </button>
            <button (click)="quickLogin('ivan@example.com', 'student123')" class="btn-test">
              👨‍🎓 Студент (Іван)
            </button>
            <button (click)="quickLogin('maria@example.com', 'student456')" class="btn-test">
              👩‍🎓 Студент (Марія)
            </button>
          </div>
        </div>

        <div *ngIf="activeTab === 'register'" class="form">
          <h3>Реєстрація</h3>
          <form (ngSubmit)="onRegister()">
            <div class="form-group">
              <label>Ім'я:</label>
              <input type="text" [(ngModel)]="registerData.name" name="name" required>
            </div>
            <div class="form-group">
              <label>Email:</label>
              <input type="email" [(ngModel)]="registerData.email" name="email" required>
            </div>
            <div class="form-group">
              <label>Пароль:</label>
              <input type="password" [(ngModel)]="registerData.password" name="password" required>
            </div>
            <div class="form-group">
              <label>Роль:</label>
              <select [(ngModel)]="registerData.role" name="role">
                <option value="student">Студент</option>
                <option value="teacher">Викладач</option>
              </select>
            </div>
            <div class="form-group" *ngIf="registerData.role === 'student'">
              <label>Група:</label>
              <input type="text" [(ngModel)]="registerData.group" name="group" placeholder="ПЗ-41">
            </div>
            <button type="submit" class="btn-primary">Зареєструватися</button>
          </form>
        </div>

        <div *ngIf="error" class="error">{{ error }}</div>
        <div *ngIf="loading" class="loading">Завантаження...</div>
      </div>
    </div>
  `,
  styles: [`
    .login-container {
      display: flex;
      justify-content: center;
      align-items: center;
      min-height: 100vh;
      background: linear-gradient(135deg, #667eea 0%, #764ba2 100%);
      padding: 20px;
    }

    .login-card {
      background: white;
      border-radius: 16px;
      padding: 40px;
      box-shadow: 0 20px 60px rgba(0,0,0,0.3);
      max-width: 500px;
      width: 100%;
    }

    h1 {
      text-align: center;
      color: #333;
      margin-bottom: 10px;
    }

    h2 {
      text-align: center;
      color: #667eea;
      font-size: 1.2rem;
      margin-bottom: 30px;
    }

    .tabs {
      display: flex;
      gap: 10px;
      margin-bottom: 30px;
    }

    .tabs button {
      flex: 1;
      padding: 12px;
      border: 2px solid #667eea;
      background: white;
      color: #667eea;
      border-radius: 8px;
      cursor: pointer;
      font-size: 16px;
      font-weight: 600;
      transition: all 0.3s;
    }

    .tabs button.active {
      background: #667eea;
      color: white;
    }

    .form-group {
      margin-bottom: 20px;
    }

    label {
      display: block;
      margin-bottom: 8px;
      color: #333;
      font-weight: 600;
    }

    input, select {
      width: 100%;
      padding: 12px;
      border: 2px solid #e0e0e0;
      border-radius: 8px;
      font-size: 16px;
      transition: border-color 0.3s;
      box-sizing: border-box;
    }

    input:focus, select:focus {
      outline: none;
      border-color: #667eea;
    }

    .btn-primary {
      width: 100%;
      padding: 14px;
      background: #667eea;
      color: white;
      border: none;
      border-radius: 8px;
      font-size: 16px;
      font-weight: 600;
      cursor: pointer;
      transition: background 0.3s;
    }

    .btn-primary:hover {
      background: #5568d3;
    }

    .test-users {
      margin-top: 30px;
      padding-top: 30px;
      border-top: 2px solid #e0e0e0;
    }

    .test-users h4 {
      text-align: center;
      color: #666;
      margin-bottom: 15px;
    }

    .btn-test {
      width: 100%;
      padding: 10px;
      margin-bottom: 10px;
      background: #f5f5f5;
      border: 2px solid #e0e0e0;
      border-radius: 8px;
      cursor: pointer;
      font-size: 14px;
      transition: all 0.3s;
    }

    .btn-test:hover {
      background: #667eea;
      color: white;
      border-color: #667eea;
    }

    .error {
      margin-top: 20px;
      padding: 12px;
      background: #fee;
      color: #c33;
      border-radius: 8px;
      text-align: center;
    }

    .loading {
      margin-top: 20px;
      text-align: center;
      color: #667eea;
    }
  `]
})
export class LoginComponent {
  activeTab: 'login' | 'register' = 'login';
  loginData: LoginRequest = { email: '', password: '' };
  registerData: any = { name: '', email: '', password: '', role: 'student', group: '' };
  error = '';
  loading = false;

  constructor(
    private authService: AuthService,
    private router: Router
  ) {}

  onLogin(): void {
    this.error = '';
    this.loading = true;
    
    console.log('[Login] Attempting login...');
    this.authService.login(this.loginData).subscribe({
      next: () => {
        console.log('[Login] Login successful, navigating to dashboard');
        this.loading = false;
        this.router.navigate(['/dashboard']);
      },
      error: (err) => {
        console.error('[Login] Login failed:', err);
        this.error = 'Невірний email або пароль';
        this.loading = false;
      }
    });
  }

  onRegister(): void {
    this.error = '';
    this.loading = true;
    
    this.authService.register(this.registerData).subscribe({
      next: () => {
        this.router.navigate(['/dashboard']);
      },
      error: (err) => {
        this.error = 'Помилка реєстрації';
        this.loading = false;
      }
    });
  }

  quickLogin(email: string, password: string): void {
    this.loginData = { email, password };
    this.onLogin();
  }
}
